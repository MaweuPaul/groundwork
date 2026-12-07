from datetime import date
from uuid import uuid4

import pytest

from app.errors import JobError
from app.models import Job, Methodology
from app.plugins.flood_s1.compute import baseline_windows, check_supported, summarize

METHODOLOGY = Methodology(
    slug="flood-s1",
    version="1.0.0",
    index_type="flood",
    satellite="sentinel-1",
    bands=["VV"],
    cloud_mask=None,
    max_cloud_pct=20.0,
    composite_method="per_pass",
)


def job(parameters=None, start=date(2022, 8, 15), end=date(2022, 9, 30)):
    return Job(
        job_id=uuid4(),
        snapshot_id=uuid4(),
        attempt=1,
        methodology_id=uuid4(),
        methodology_version="1.0.0",
        date_start=start,
        date_end=end,
        parameters=parameters if parameters is not None else {"water_vv_db": -18},
        geometry_geojson="{}",
    )


JUDGED = 1000


def scene(day, n=1):
    return [f"S1A_IW_GRDH_1SDV_{day}T011030_{n}", 1661000000000, "A", "ASCENDING", 1700000000000000]


def window(*flooded, pixels=JUDGED, day0=10):
    days = [[f"2022-08-{day0 + i}", f, pixels] for i, f in enumerate(flooded)]
    return {"days": days, "scenes": [scene(d[0].replace("-", ""), i) for i, d in enumerate(days)]}


def info(win=None, years=None, judged=JUDGED, parcel=1000):
    if years is None:
        years = [window(1.0, 2.0), window(0.5, 1.5), window(1.0, 1.0), window(0.0, 3.0), window(1.0, 2.0)]
    return {
        "parcel_pixels": parcel,
        "judged_pixels": judged,
        "mask_sources": [
            ["JRC/GSW1_4/GlobalSurfaceWater", 448243200000, 1749155812798175],
            ["N26_00_E067_00", 1136073600000, 1781001009524270],
        ],
        "window": win if win is not None else window(0.1, 7.6, 27.9, 23.2),
        "baseline": years,
    }


def test_peak_is_compared_with_earlier_years_peaks():
    result = summarize(info(), job())
    m = {slug: x.value for slug, x in result.measurements.items()}
    assert m["flood_peak_pct"] == 27.9
    assert m["flood_mean_pct"] == pytest.approx((0.1 + 7.6 + 27.9 + 23.2) / 4)
    assert m["flood_baseline_peak_pct"] == pytest.approx(1.9)  # mean of 2, 1.5, 1, 3, 2
    assert m["flood_peak_anomaly_pct"] == pytest.approx(26.0)
    assert m["flood_passes"] == 4
    assert m["flood_assessed_pct"] == 100
    assert result.measurements["flood_baseline_peak_pct"].metadata["year_peaks"] == {
        "2021": 2.0, "2020": 1.5, "2019": 1.0, "2018": 3.0, "2017": 2.0,
    }
    assert result.measurements["flood_peak_pct"].metadata["water_vv_db"] == -18
    assert result.flags == {}


def test_a_pass_covering_too_little_of_the_parcel_is_left_out():
    win = window(1.0, 2.0)
    win["days"].append(["2022-08-20", 90.0, JUDGED // 2 - 1])
    result = summarize(info(win), job())
    assert result.measurements["flood_peak_pct"].value == 2.0
    assert result.measurements["flood_passes"].value == 2


def test_years_with_too_few_passes_dont_count():
    years = [window(9.0), window(1.0, 1.0), window(), window(2.0, 2.0), window(3.0, 3.0)]
    result = summarize(info(years=years), job())
    meta = result.measurements["flood_baseline_peak_pct"].metadata
    assert meta["year_peaks"] == {"2020": 1.0, "2018": 2.0, "2017": 3.0}
    assert meta["skipped_passes"] == {"2021": 1, "2019": 0}


def test_fewer_than_three_counted_years_fails():
    with pytest.raises(JobError) as err:
        summarize(info(years=[window(1.0, 1.0), window(2.0, 2.0), window(), window(1.0), window()]), job())
    assert err.value.code == "INSUFFICIENT_BASELINE"
    assert not err.value.retryable


def test_no_usable_pass_in_the_window_fails():
    with pytest.raises(JobError) as err:
        summarize(info(window(5.0, pixels=10)), job())
    assert err.value.code == "NO_IMAGERY"


def test_a_parcel_with_no_judged_ground_fails():
    with pytest.raises(JobError) as err:
        summarize(info(judged=0), job())
    assert err.value.code == "NO_IMAGERY"


def test_mostly_unjudged_parcel_is_flagged():
    result = summarize(info(judged=300, win=window(1.0, pixels=300), years=[window(1, 1, pixels=300)] * 5), job())
    assert result.measurements["flood_assessed_pct"].value == 30
    assert "30.0%" in result.flags["low_coverage"]


def test_passes_and_masks_are_sources_with_versions():
    scenes = summarize(info(), job()).scenes
    radar = [s for s in scenes if s.satellite.startswith("sentinel-1")]
    assert radar[0].satellite == "sentinel-1a"
    assert radar[0].asset_uri.startswith("COPERNICUS/S1_GRD/S1A_IW_GRDH")
    assert radar[0].cloud_cover_pct is None
    masks = {s.scene_id: s for s in scenes if not s.satellite.startswith("sentinel-1")}
    assert masks["JRC/GSW1_4/GlobalSurfaceWater"].source_version == "1749155812798175"
    assert masks["N26_00_E067_00"].asset_uri == "COPERNICUS/DEM/GLO30_2024_1/N26_00_E067_00"


def test_baseline_starts_in_2017():
    windows = baseline_windows(date(2019, 3, 1), date(2019, 5, 31))
    assert [s.year for s, _ in windows] == [2018, 2017]


def test_only_this_methodology_is_supported():
    check_supported(METHODOLOGY)
    with pytest.raises(JobError):
        check_supported(Methodology(**{**METHODOLOGY.__dict__, "bands": ["VH"]}))
