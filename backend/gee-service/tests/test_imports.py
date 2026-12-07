import importlib

import pytest


@pytest.mark.parametrize("module", ["app.config", "app.earth_engine", "app.errors", "app.contract", "app.queue", "app.plugins.ndvi_s2_median", "app.plugins.chirps_rain_season", "app.plugins.landcover_dynamic_world", "app.plugins.ndvi_anomaly_s2", "app.plugins.land_profile", "app.plugins.water_history_jrc", "app.plugins.flood_s1", "app.windows", "app.registry", "app.worker"])
def test_module_imports(module):
    importlib.import_module(module)
