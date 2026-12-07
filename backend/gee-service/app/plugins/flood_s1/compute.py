"""Flooding in a window from Sentinel-1 radar (methodology flood-s1@1.0.0).

Radar sees through cloud, so rainy-season floods that optical imagery misses are measured.
On each day Sentinel-1 passed over the parcel, smoothed VV backscatter below the water
threshold counts as open water. Ground that can't be judged is left out: permanent water in
JRC Global Surface Water (a dam isn't a flood) and slopes over 5°, where radar shadow also
looks like water. The window's peak flooded share is compared with the same calendar window
in up to five earlier years (none before 2017); only earlier years count, so a sealed result
doesn't change later.
"""

import json
from datetime import date, datetime, timezone
from statistics import fmean
from typing import Any

import ee

from app.contract import Measurement, Result, Scene, version_text
from app.errors import JobError
from app.models import Job, Methodology
from app.plugins.flood_s1.manifest import (
    BAND,
    BASELINE_FIRST_YEAR,
    BASELINE_MAX_YEARS,
    BASELINE_MIN_PASSES,
    BASELINE_MIN_YEARS,
    DEM_COLLECTION,
    GSW_ASSET,
    MANIFEST,
    MAX_SLOPE_DEG,
    MIN_PASS_COVER,
    S1_COLLECTION,
    SCALE_M,
    SMOOTH_M,
)
from app.windows import end_exclusive, shift_years

PROVIDER = "Copernicus Sentinel-1 (European Space Agency) via Google Earth Engine"
JRC_PROVIDER = "EC JRC / Google Global Surface Water via Google Earth Engine"
DEM_PROVIDER = "Copernicus DEM GLO-30 (European Space Agency) via Google Earth Engine"
PROCESSING_LEVEL = "GRD, calibrated and terrain-corrected backscatter (dB)"
SCENE_PROPERTIES = ["system:index", "system:time_start", "platform_number", "orbitProperties_pass", "system:version"]


def water_threshold(parameters: dict[str, Any]) -> float:
    if "water_vv_db" in parameters:
        return float(parameters["water_vv_db"])
    return next(p.default for p in MANIFEST.parameters if p.name == "water_vv_db")


def check_supported(m: Methodology) -> None:
    supported = (
        m.index_type == "flood"
        and m.satellite == "sentinel-1"
        and m.bands == [BAND]
        and m.composite_method == "per_pass"
    )
    if not supported:
        raise JobError(
            "UNSUPPORTED_METHODOLOGY",
            f"This worker can't compute {m.slug}@{m.version}.",
            retryable=False,
        )


def baseline_windows(date_start: date, date_end: date) -> list[tuple[date, date]]:
    """The same calendar window in each earlier year, most recent first."""
    windows = []
    for back in range(1, BASELINE_MAX_YEARS + 1):
        start = shift_years(date_start, -back)
        if start.year < BASELINE_FIRST_YEAR:
            break
        windows.append((start, shift_years(date_end, -back)))
    return windows


def dem_tiles(geometry: ee.Geometry) -> ee.ImageCollection:
    return ee.ImageCollection(DEM_COLLECTION).filterBounds(geometry)


def judged_ground(geometry: ee.Geometry) -> ee.Image:
    """1 where water can be judged: not permanent water, not steep."""
    permanent = ee.Image(GSW_ASSET).select("seasonality").unmask(0).eq(12)
    tiles = dem_tiles(geometry)
    dem = tiles.select("DEM").mosaic().setDefaultProjection(tiles.first().select("DEM").projection())
    steep = ee.Terrain.slope(dem).gt(MAX_SLOPE_DEG)
    return permanent.Not().And(steep.Not()).selfMask().rename("judged")


def window_passes(geometry: ee.Geometry, judged: ee.Image, start: date, end: date, threshold: float) -> ee.Dictionary:
    """Each pass day's flooded share and judged pixel count, and the scenes read."""
    scenes = (
        ee.ImageCollection(S1_COLLECTION)
        .filterBounds(geometry)
        .filterDate(start.isoformat(), end_exclusive(end))
        .filter(ee.Filter.eq("instrumentMode", "IW"))
        .filter(ee.Filter.listContains("transmitterReceiverPolarisation", BAND))
        .select(BAND)
    )
    days = scenes.aggregate_array("system:time_start").map(lambda t: ee.Date(t).format("YYYY-MM-dd")).distinct()

    def one_day(day):
        day = ee.Date.parse("YYYY-MM-dd", day)
        # A pass can be split across adjacent scenes; the day's scenes together cover the parcel.
        same_day = scenes.filterDate(day, day.advance(1, "day"))
        vv = same_day.mosaic().setDefaultProjection(same_day.first().projection())
        water = vv.focalMedian(SMOOTH_M, "circle", "meters").lt(threshold).multiply(100).updateMask(judged)
        stats = water.rename("w").reduceRegion(
            reducer=ee.Reducer.mean().combine(ee.Reducer.count(), sharedInputs=True),
            geometry=geometry,
            scale=SCALE_M,
            maxPixels=1e10,
            tileScale=4,
        )
        return ee.List([day.format("YYYY-MM-dd"), stats.get("w_mean"), stats.get("w_count")])

    return ee.Dictionary(
        {
            "days": days.map(one_day),
            "scenes": scenes.reduceColumns(ee.Reducer.toList(len(SCENE_PROPERTIES)), SCENE_PROPERTIES).get("list"),
        }
    )


def run(job: Job, methodology: Methodology) -> Result:
    check_supported(methodology)

    geometry = ee.Geometry(json.loads(job.geometry_geojson))
    threshold = water_threshold(job.parameters)
    judged = judged_ground(geometry)
    count = ee.Reducer.count()
    gsw = ee.Image(GSW_ASSET)
    region = {"geometry": geometry, "scale": SCALE_M, "maxPixels": 1e10, "tileScale": 4}

    # One round trip for everything.
    info = ee.Dictionary(
        {
            "parcel_pixels": ee.Image.constant(1).rename("px").reduceRegion(reducer=count, **region).get("px"),
            "judged_pixels": judged.reduceRegion(reducer=count, **region).get("judged"),
            "mask_sources": ee.List([[GSW_ASSET, gsw.get("system:time_start"), gsw.get("system:version")]]).cat(
                dem_tiles(geometry)
                .toList(100)
                .map(lambda t: ee.List([ee.Image(t).get(p) for p in ["system:index", "system:time_start", "system:version"]]))
            ),
            "window": window_passes(geometry, judged, job.date_start, job.date_end, threshold),
            "baseline": ee.List(
                [
                    window_passes(geometry, judged, start, end, threshold)
                    for start, end in baseline_windows(job.date_start, job.date_end)
                ]
            ),
        }
    ).getInfo()
    return summarize(info, job)


def usable_passes(window: dict[str, Any], judged_pixels: int) -> dict[str, float]:
    """Flooded share by pass day, for passes that covered enough of the judged ground."""
    return {
        day: flooded
        for day, flooded, pixels in window.get("days") or []
        if flooded is not None and (pixels or 0) >= MIN_PASS_COVER * judged_pixels
    }


def scene_from_row(row: list[Any]) -> Scene:
    scene_id, time_start, platform, orbit_pass, version = row
    return Scene(
        scene_id=scene_id,
        satellite=f"sentinel-1{(platform or '').lower()}",
        acquisition_time=datetime.fromtimestamp(time_start / 1000, tz=timezone.utc),
        cloud_cover_pct=None,
        product_id=f"{scene_id} ({(orbit_pass or '').lower()})" if orbit_pass else scene_id,
        provider=PROVIDER,
        processing_level=PROCESSING_LEVEL,
        asset_uri=f"{S1_COLLECTION}/{scene_id}",
        source_version=version_text(version),
    )


def mask_source(row: list[Any]) -> Scene:
    """A dataset that decided which ground is judged: the JRC water layer or a DEM tile."""
    index, time_start, version = row
    jrc = index == GSW_ASSET
    return Scene(
        scene_id=index,
        satellite="landsat" if jrc else "copernicus-dem",
        acquisition_time=datetime.fromtimestamp(time_start / 1000, tz=timezone.utc),
        cloud_cover_pct=None,
        product_id=None,
        provider=JRC_PROVIDER if jrc else DEM_PROVIDER,
        processing_level="permanent water mask" if jrc else "slope mask",
        asset_uri=GSW_ASSET if jrc else f"{DEM_COLLECTION}/{index}",
        source_version=version_text(version),
    )


def summarize(info: dict[str, Any], job: Job) -> Result:
    """Turns Earth Engine's response into measurements. A pass that covered too little of the
    parcel, or an earlier year with too few passes, is left out, never filled in."""
    threshold = water_threshold(job.parameters)
    parcel_pixels = info.get("parcel_pixels") or 0
    judged_pixels = info.get("judged_pixels") or 0
    if not judged_pixels:
        raise JobError(
            "NO_IMAGERY",
            f"None of this parcel can be judged for flooding: it's all permanent water or steeper than {MAX_SLOPE_DEG}°.",
            retryable=False,
        )
    assessed_pct = min(100.0, judged_pixels / parcel_pixels * 100) if parcel_pixels else 0.0

    window = info.get("window") or {}
    passes = usable_passes(window, judged_pixels)
    if not passes:
        raise JobError(
            "NO_IMAGERY",
            "No Sentinel-1 pass in this window covered enough of the parcel. Try a longer window.",
            retryable=False,
        )
    rows = window.get("scenes") or []

    windows = baseline_windows(job.date_start, job.date_end)
    counted: dict[str, float] = {}
    skipped: dict[str, int] = {}
    for (start, _), year in zip(windows, info.get("baseline") or []):
        year_passes = usable_passes(year, judged_pixels)
        if len(year_passes) >= BASELINE_MIN_PASSES:
            counted[str(start.year)] = max(year_passes.values())
        else:
            skipped[str(start.year)] = len(year_passes)
        rows = rows + (year.get("scenes") or [])

    if len(counted) < BASELINE_MIN_YEARS:
        raise JobError(
            "INSUFFICIENT_BASELINE",
            f"Only {len(counted)} of {len(windows)} earlier years had at least {BASELINE_MIN_PASSES} Sentinel-1 "
            f"passes over the parcel in this window; {BASELINE_MIN_YEARS} are needed. Try a longer window.",
            retryable=False,
        )

    peak = max(passes.values())
    baseline = fmean(counted.values())
    shared = {
        "scale_m": SCALE_M,
        "smoothing_m": SMOOTH_M,
        "water_vv_db": threshold,
        "max_slope_deg": MAX_SLOPE_DEG,
        "permanent_water": f"{GSW_ASSET} seasonality = 12, left out",
    }
    window_meta = {**shared, "passes": {day: round(v, 2) for day, v in passes.items()}}
    baseline_meta = {
        **shared,
        "year_peaks": counted,
        "skipped_passes": skipped,
        "first_year": BASELINE_FIRST_YEAR,
        "max_years": BASELINE_MAX_YEARS,
        "min_passes": BASELINE_MIN_PASSES,
    }
    measurements = {
        "flood_peak_pct": Measurement(peak, window_meta),
        "flood_mean_pct": Measurement(fmean(passes.values()), window_meta),
        "flood_baseline_peak_pct": Measurement(baseline, baseline_meta),
        "flood_peak_anomaly_pct": Measurement(peak - baseline, baseline_meta),
        "flood_passes": Measurement(len(passes), {"min_pass_cover": MIN_PASS_COVER}),
        "flood_assessed_pct": Measurement(
            assessed_pct, {**shared, "judged_pixels": judged_pixels, "parcel_pixels": parcel_pixels}
        ),
    }

    # A window up to a year long can share a day with the year before, and so a scene.
    unique = {row[0]: row for row in rows}
    scenes = [scene_from_row(row) for row in unique.values()] + [mask_source(row) for row in info.get("mask_sources") or []]

    flags = {}
    if assessed_pct < 50:
        flags["low_coverage"] = (
            f"Only {assessed_pct:.1f}% of the parcel could be judged; the rest is permanent water "
            f"or steeper than {MAX_SLOPE_DEG}°."
        )
    return Result(measurements=measurements, scenes=scenes, flags=flags)
