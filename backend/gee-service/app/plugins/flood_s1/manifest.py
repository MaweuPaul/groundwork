from app.contract import Manifest, Parameter

S1_COLLECTION = "COPERNICUS/S1_GRD"
BAND = "VV"
GSW_ASSET = "JRC/GSW1_4/GlobalSurfaceWater"
DEM_COLLECTION = "COPERNICUS/DEM/GLO30_2024_1"

# Water is judged on 20 m pixels after a 30 m median, which suppresses radar speckle.
SCALE_M = 20
SMOOTH_M = 30

# Radar shadow on slopes looks like water, so steeper ground isn't judged.
MAX_SLOPE_DEG = 5

# A pass counts only if it covers at least this share of the parcel's judged ground.
MIN_PASS_COVER = 0.5

# Sentinel-1 covers the world every few days from 2017, so baselines start there.
BASELINE_FIRST_YEAR = 2017
BASELINE_MAX_YEARS = 5
BASELINE_MIN_YEARS = 3
BASELINE_MIN_PASSES = 2

MANIFEST = Manifest(
    slug="flood-s1",
    version="1.0.0",
    parameters=[
        Parameter("water_vv_db", "Water threshold (VV, dB)", "number", -24, -12, -18),
    ],
    measurements=[
        "flood_peak_pct",
        "flood_mean_pct",
        "flood_baseline_peak_pct",
        "flood_peak_anomaly_pct",
        "flood_passes",
        "flood_assessed_pct",
    ],
)
