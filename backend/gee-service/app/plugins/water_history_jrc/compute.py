"""Surface water history for one parcel (methodology water-history-jrc@1.0.0). Windowless: the
snapshot's dates are the day it was read, and the dataset doesn't depend on them.

JRC Global Surface Water maps where water was seen in every Landsat view from March 1984 to
the end of 2021. Each share is the part of the parcel's 30 m pixels that meets its test: ever
under water, under water in at least the frequent water setting's share of observations, or
under water for some or all months of 2021.
"""

import json
from datetime import datetime, timezone
from typing import Any

import ee

from app.contract import Measurement, Result, Scene, version_text
from app.errors import JobError
from app.models import Job, Methodology
from app.plugins.water_history_jrc.manifest import ASSET, MANIFEST, SCALE_M, SEASONALITY_YEAR

PROVIDER = "EC JRC / Google Global Surface Water via Google Earth Engine"
BANDS = ["max_extent", "occurrence", "seasonality"]

# measurement: (band read, what the share means), sealed in each measurement's metadata.
TESTS = {
    "water_ever_pct": ("max_extent", "water seen at least once, 1984-2021"),
    "water_frequent_pct": ("occurrence", "water in at least frequent_water_pct of observations"),
    "water_seasonal_pct": ("seasonality", f"water for 1 to 11 months of {SEASONALITY_YEAR}"),
    "water_permanent_pct": ("seasonality", f"water for all 12 months of {SEASONALITY_YEAR}"),
    "water_occurrence_mean_pct": ("occurrence", "mean share of observations with water"),
}


def frequent_water_pct(parameters: dict[str, Any]) -> float:
    if "frequent_water_pct" in parameters:
        return float(parameters["frequent_water_pct"])
    return next(p.default for p in MANIFEST.parameters if p.name == "frequent_water_pct")


def check_supported(m: Methodology) -> None:
    supported = (
        m.index_type == "water_history"
        and m.satellite == "landsat"
        and m.bands == BANDS
        and m.composite_method == "mean"
    )
    if not supported:
        raise JobError(
            "UNSUPPORTED_METHODOLOGY",
            f"This worker can't compute {m.slug}@{m.version}.",
            retryable=False,
        )


def run(job: Job, methodology: Methodology) -> Result:
    check_supported(methodology)

    geometry = ee.Geometry(json.loads(job.geometry_geojson))
    gsw = ee.Image(ASSET)
    # max_extent covers all mapped ground; the other bands are masked where water was never
    # seen, and those pixels count as dry rather than missing.
    mapped = gsw.select("max_extent").mask()
    occurrence = gsw.select("occurrence").unmask(0).updateMask(mapped)
    seasonality = gsw.select("seasonality").unmask(0).updateMask(mapped)
    shares = ee.Image.cat(
        [
            gsw.select("max_extent").multiply(100).rename("water_ever_pct"),
            occurrence.gte(frequent_water_pct(job.parameters)).multiply(100).rename("water_frequent_pct"),
            seasonality.gte(1).And(seasonality.lt(12)).multiply(100).rename("water_seasonal_pct"),
            seasonality.eq(12).multiply(100).rename("water_permanent_pct"),
            occurrence.rename("water_occurrence_mean_pct"),
        ]
    )

    # One round trip for everything.
    info = ee.Dictionary(
        {
            "values": shares.reduceRegion(
                reducer=ee.Reducer.mean(), geometry=geometry, scale=SCALE_M, maxPixels=1e10, tileScale=4
            ),
            "source": ee.List([gsw.get(p) for p in ["system:time_start", "system:version"]]),
        }
    ).getInfo()
    return summarize(info, job)


def summarize(info: dict[str, Any], job: Job) -> Result:
    """Turns Earth Engine's response into measurements. A parcel the dataset doesn't map fails
    the snapshot instead of reading as dry."""
    values = info.get("values") or {}
    if any(values.get(slug) is None for slug in TESTS):
        raise JobError(
            "NO_IMAGERY",
            "Global Surface Water doesn't map this parcel; it covers land between about 60°S and 80°N.",
            retryable=False,
        )

    frequent = frequent_water_pct(job.parameters)
    measurements = {}
    for slug, (band, meaning) in TESTS.items():
        metadata = {"scale_m": SCALE_M, "dataset": ASSET, "band": band, "test": meaning}
        if slug == "water_frequent_pct":
            metadata["frequent_water_pct"] = frequent
        measurements[slug] = Measurement(values[slug], metadata)

    time_start, version = info.get("source") or [None, None]
    scenes = [
        Scene(
            scene_id=ASSET,
            satellite="landsat",
            acquisition_time=datetime.fromtimestamp(time_start / 1000, tz=timezone.utc),
            cloud_cover_pct=None,
            product_id=None,
            provider=PROVIDER,
            processing_level="surface water history 1984-2021",
            asset_uri=ASSET,
            source_version=version_text(version),
        )
    ]
    return Result(measurements=measurements, scenes=scenes)
