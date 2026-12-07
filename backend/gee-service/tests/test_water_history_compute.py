from datetime import date
from uuid import uuid4

import pytest

from app.errors import JobError
from app.models import Job, Methodology
from app.plugins.water_history_jrc.compute import check_supported, summarize

METHODOLOGY = Methodology(
    slug="water-history-jrc",
    version="1.0.0",
    index_type="water_history",
    satellite="landsat",
    bands=["max_extent", "occurrence", "seasonality"],
    cloud_mask=None,
    max_cloud_pct=20.0,
    composite_method="mean",
)


def job(parameters=None):
    return Job(
        job_id=uuid4(),
        snapshot_id=uuid4(),
        attempt=1,
        methodology_id=uuid4(),
        methodology_version="1.0.0",
        date_start=date(2026, 12, 7),
        date_end=date(2026, 12, 7),
        parameters=parameters if parameters is not None else {"frequent_water_pct": 25},
        geometry_geojson="{}",
    )


VALUES = {
    "water_ever_pct": 7.44,
    "water_frequent_pct": 2.65,
    "water_seasonal_pct": 4.0,
    "water_permanent_pct": 0.18,
    "water_occurrence_mean_pct": 1.6,
}
SOURCE = [448243200000, 1749155812798175]


def info(values=VALUES):
    return {"values": values, "source": SOURCE}


def test_every_share_is_reported_with_its_test():
    result = summarize(info(), job())
    assert {slug: m.value for slug, m in result.measurements.items()} == VALUES
    assert result.measurements["water_ever_pct"].metadata["band"] == "max_extent"
    assert "2021" in result.measurements["water_permanent_pct"].metadata["test"]
    assert result.measurements["water_frequent_pct"].metadata["frequent_water_pct"] == 25
    assert result.flags == {}


def test_frequent_water_defaults_when_not_given():
    result = summarize(info(), job({}))
    assert result.measurements["water_frequent_pct"].metadata["frequent_water_pct"] == 25


def test_a_dry_parcel_reads_zero_not_missing():
    dry = {slug: 0 for slug in VALUES}
    result = summarize(info(dry), job())
    assert all(m.value == 0 for m in result.measurements.values())


def test_the_dataset_is_the_source_with_its_version():
    [scene] = summarize(info(), job()).scenes
    assert scene.scene_id == "JRC/GSW1_4/GlobalSurfaceWater"
    assert scene.acquisition_time.date() == date(1984, 3, 16)
    assert scene.source_version == "1749155812798175"
    assert scene.cloud_cover_pct is None


def test_an_unmapped_parcel_fails_permanently():
    with pytest.raises(JobError) as err:
        summarize(info({**VALUES, "water_ever_pct": None}), job())
    assert err.value.code == "NO_IMAGERY"
    assert not err.value.retryable


def test_only_this_methodology_is_supported():
    check_supported(METHODOLOGY)
    with pytest.raises(JobError):
        check_supported(Methodology(**{**METHODOLOGY.__dict__, "bands": ["occurrence"]}))
