from app.contract import Manifest, Parameter

ASSET = "JRC/GSW1_4/GlobalSurfaceWater"

# Landsat's resolution; every share is counted per pixel at it.
SCALE_M = 30

# The dataset's last full year, which its seasonality band describes.
SEASONALITY_YEAR = 2021

MANIFEST = Manifest(
    slug="water-history-jrc",
    version="1.0.0",
    parameters=[
        Parameter("frequent_water_pct", "Frequent water (% of observations)", "number", 5, 95, 25),
    ],
    measurements=[
        "water_ever_pct",
        "water_frequent_pct",
        "water_seasonal_pct",
        "water_permanent_pct",
        "water_occurrence_mean_pct",
    ],
)
