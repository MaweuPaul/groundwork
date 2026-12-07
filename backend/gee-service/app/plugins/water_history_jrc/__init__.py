from app.contract import Plugin
from app.plugins.water_history_jrc import compute
from app.plugins.water_history_jrc.manifest import MANIFEST

PLUGIN = Plugin(manifest=MANIFEST, compute=compute.run)
