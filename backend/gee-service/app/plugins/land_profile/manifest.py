from app.contract import Manifest, Parameter

ISDA_PREFIX = "ISDASOIL/Africa/v1"
DEM_COLLECTION = "COPERNICUS/DEM/GLO30"
DEM_BAND = "DEM"

# Both datasets are 30 m; every value is averaged over the parcel at that scale.
SCALE_M = 30

# iSDAsoil stores each property transformed to fit an integer; these undo it (from the
# dataset's documentation). Each is applied per pixel, before averaging. measurement: (asset, band, transform)
SOIL = {
    "soil_ph": ("ph", "mean_0_20", "x / 10"),
    "soil_organic_carbon": ("carbon_organic", "mean_0_20", "exp(x / 10) - 1"),
    "soil_nitrogen": ("nitrogen_total", "mean_0_20", "exp(x / 100) - 1"),
    "soil_clay_pct": ("clay_content", "mean_0_20", "x"),
    "bedrock_depth_cm": ("bedrock_depth", "mean_0_200", "x"),
}

MANIFEST = Manifest(
    slug="land-profile",
    version="1.0.0",
    parameters=[
        Parameter("steep_slope_deg", "Steep slope (degrees)", "number", 2, 45, 15),
    ],
    measurements=[*SOIL, "elevation_m", "slope_mean_deg", "slope_steep_pct"],
)
