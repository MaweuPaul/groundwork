from datetime import date
from uuid import uuid4

import pytest

from app.errors import JobError
from app.models import Job, Methodology
from app.plugins.land_profile.compute import check_supported, summarize

METHODOLOGY = Methodology(
    slug="land-profile",
    version="1.0.0",
    index_type="land_profile",
    satellite="isdasoil+copernicus-dem",
    bands=["ph", "carbon_organic", "nitrogen_total", "clay_content", "bedrock_depth", "DEM"],
    cloud_mask=None,
    max_cloud_pct=20.0,
    composite_method="mean",
)

JOB = Job(
    job_id=uuid4(),
    snapshot_id=uuid4(),
    attempt=1,
    methodology_id=uuid4(),
    methodology_version="1.0.0",
    date_start=date(2026, 12, 5),
    date_end=date(2026, 12, 5),
    parameters={"steep_slope_deg": 15},
    geometry_geojson="{}",
)

VALUES = {
    "soil_ph": 5.8,
    "soil_organic_carbon": 18.1,
    "soil_nitrogen": 2.0,
    "soil_clay_pct": 39.0,
    "bedrock_depth_cm": 199.9,
    "elevation_m": 1830.0,
    "slope_mean_deg": 4.2,
    "slope_steep_pct": 3.5,
}
ISDA_ROW = ["0", 978307200000, 1648046176162799]
DEM_ROW = ["S01_00_E037_00", 1136073600000, 1675473626804529]


def info(values=VALUES, soil=5, dem=(DEM_ROW,)):
    return {"values": values, "soil_sources": [ISDA_ROW] * soil, "dem_sources": list(dem)}


def test_every_value_is_reported_with_its_dataset():
    result = summarize(info(), JOB)
    assert {slug: m.value for slug, m in result.measurements.items()} == VALUES
    assert result.measurements["soil_ph"].metadata["transform"] == "x / 10"
    assert result.measurements["bedrock_depth_cm"].metadata["band"] == "mean_0_200"
    assert result.measurements["slope_steep_pct"].metadata["steep_slope_deg"] == 15
    assert result.flags == {}


def test_each_dataset_is_a_source_with_its_version():
    result = summarize(info(), JOB)
    ids = [s.scene_id for s in result.scenes]
    assert ids[:5] == [
        "ISDASOIL/Africa/v1/ph",
        "ISDASOIL/Africa/v1/carbon_organic",
        "ISDASOIL/Africa/v1/nitrogen_total",
        "ISDASOIL/Africa/v1/clay_content",
        "ISDASOIL/Africa/v1/bedrock_depth",
    ]
    assert ids[5] == "S01_00_E037_00"
    assert result.scenes[5].asset_uri == "COPERNICUS/DEM/GLO30/S01_00_E037_00"
    assert result.scenes[0].source_version == "1648046176162799"
    assert result.scenes[0].acquisition_time.year == 2001


def test_a_parcel_outside_africa_fails_permanently():
    with pytest.raises(JobError) as err:
        summarize(info({**VALUES, "soil_ph": None}), JOB)
    assert err.value.code == "NO_IMAGERY"
    assert "Africa" in err.value.message
    assert not err.value.retryable


def test_no_elevation_tiles_fails():
    with pytest.raises(JobError) as err:
        summarize(info(dem=()), JOB)
    assert err.value.code == "NO_IMAGERY"


def test_only_this_methodology_is_supported():
    check_supported(METHODOLOGY)
    with pytest.raises(JobError):
        check_supported(Methodology(**{**METHODOLOGY.__dict__, "bands": ["ph", "DEM"]}))
