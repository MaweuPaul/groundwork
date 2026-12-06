"""Soil and terrain for one parcel (methodology land-profile@1.0.0). Windowless: the snapshot's
dates are the day it was read, and the datasets don't depend on them.

Topsoil properties come from iSDAsoil's 30 m predictions for Africa, undone from their stored
form per pixel and averaged over the parcel. Elevation and slope come from the Copernicus
30 m elevation model; steep ground is the share of the parcel above the steep slope setting.
Each dataset read is listed as a source with its Earth Engine version.
"""

import json
from datetime import datetime, timezone
from typing import Any

import ee

from app.contract import Measurement, Result, Scene, version_text
from app.errors import JobError
from app.models import Job, Methodology
from app.plugins.land_profile.manifest import DEM_BAND, DEM_COLLECTION, ISDA_PREFIX, MANIFEST, SCALE_M, SOIL

ISDA_PROVIDER = "iSDAsoil (Innovative Solutions for Decision Agriculture) via Google Earth Engine"
DEM_PROVIDER = "Copernicus DEM GLO-30 (European Space Agency) via Google Earth Engine"
SOURCE_PROPERTIES = ["system:index", "system:time_start", "system:version"]


def steep_slope_deg(parameters: dict[str, Any]) -> float:
    if "steep_slope_deg" in parameters:
        return float(parameters["steep_slope_deg"])
    return next(p.default for p in MANIFEST.parameters if p.name == "steep_slope_deg")


def check_supported(m: Methodology) -> None:
    supported = (
        m.index_type == "land_profile"
        and m.satellite == "isdasoil+copernicus-dem"
        and m.bands == [asset for asset, _, _ in SOIL.values()] + [DEM_BAND]
        and m.composite_method == "mean"
    )
    if not supported:
        raise JobError(
            "UNSUPPORTED_METHODOLOGY",
            f"This worker can't compute {m.slug}@{m.version}.",
            retryable=False,
        )


def source_info(image: ee.Image) -> ee.List:
    return ee.List([image.get(p) for p in SOURCE_PROPERTIES])


def run(job: Job, methodology: Methodology) -> Result:
    check_supported(methodology)

    geometry = ee.Geometry(json.loads(job.geometry_geojson))
    region = {"geometry": geometry, "scale": SCALE_M, "maxPixels": 1e10, "tileScale": 4}

    soil_images = {slug: ee.Image(f"{ISDA_PREFIX}/{asset}") for slug, (asset, _, _) in SOIL.items()}
    soil = ee.Image.cat(
        [
            soil_images[slug].select(band).expression(transform, {"x": soil_images[slug].select(band)}).rename(slug)
            for slug, (_, band, transform) in SOIL.items()
        ]
    )

    tiles = ee.ImageCollection(DEM_COLLECTION).filterBounds(geometry)
    # A mosaic has no native projection; slope needs one, so it takes the tiles' own.
    dem = tiles.select(DEM_BAND).mosaic().setDefaultProjection(tiles.first().select(DEM_BAND).projection())
    slope = ee.Terrain.slope(dem)
    terrain = ee.Image.cat(
        [
            dem.rename("elevation_m"),
            slope.rename("slope_mean_deg"),
            slope.gt(steep_slope_deg(job.parameters)).multiply(100).rename("slope_steep_pct"),
        ]
    )

    # One round trip for everything.
    info = ee.Dictionary(
        {
            "values": soil.addBands(terrain).reduceRegion(reducer=ee.Reducer.mean(), **region),
            "soil_sources": ee.List([source_info(image) for image in soil_images.values()]),
            "dem_sources": tiles.toList(100).map(lambda tile: source_info(ee.Image(tile))),
        }
    ).getInfo()
    return summarize(info, job)


def scene(row: list[Any], scene_id: str, asset_uri: str, satellite: str, provider: str, level: str) -> Scene:
    _, time_start, version = row
    return Scene(
        scene_id=scene_id,
        satellite=satellite,
        acquisition_time=datetime.fromtimestamp(time_start / 1000, tz=timezone.utc),
        cloud_cover_pct=None,
        product_id=None,
        provider=provider,
        processing_level=level,
        asset_uri=asset_uri,
        source_version=version_text(version),
    )


def summarize(info: dict[str, Any], job: Job) -> Result:
    """Turns Earth Engine's response into measurements. A value the datasets don't have for
    this parcel fails the snapshot instead of being left out."""
    values = info.get("values") or {}
    missing_soil = [slug for slug in SOIL if values.get(slug) is None]
    if missing_soil:
        raise JobError(
            "NO_IMAGERY",
            "No iSDAsoil data over this parcel; iSDAsoil covers Africa only.",
            retryable=False,
        )
    dem_rows = info.get("dem_sources") or []
    if not dem_rows or values.get("elevation_m") is None:
        raise JobError("NO_IMAGERY", "No Copernicus elevation data over this parcel.", retryable=False)

    steep = steep_slope_deg(job.parameters)
    measurements = {
        slug: Measurement(
            values[slug],
            {
                "scale_m": SCALE_M,
                "dataset": f"{ISDA_PREFIX}/{asset}",
                "band": band,  # e.g. mean_0_20: the mean prediction for 0-20 cm
                "transform": transform,
            },
        )
        for slug, (asset, band, transform) in SOIL.items()
    }
    terrain_meta = {"scale_m": SCALE_M, "dataset": DEM_COLLECTION}
    measurements["elevation_m"] = Measurement(values["elevation_m"], terrain_meta)
    measurements["slope_mean_deg"] = Measurement(values["slope_mean_deg"], terrain_meta)
    measurements["slope_steep_pct"] = Measurement(values["slope_steep_pct"], {**terrain_meta, "steep_slope_deg": steep})

    soil_rows = info.get("soil_sources") or []
    scenes = [
        scene(row, f"{ISDA_PREFIX}/{asset}", f"{ISDA_PREFIX}/{asset}", "isdasoil", ISDA_PROVIDER, "soil property prediction")
        for row, (asset, _, _) in zip(soil_rows, SOIL.values())
    ] + [
        scene(row, row[0], f"{DEM_COLLECTION}/{row[0]}", "copernicus-dem", DEM_PROVIDER, "digital elevation model")
        for row in dem_rows
    ]
    return Result(measurements=measurements, scenes=scenes)
