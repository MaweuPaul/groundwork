from app.contract import Plugin
from app.plugins.flood_s1 import compute
from app.plugins.flood_s1.manifest import MANIFEST

PLUGIN = Plugin(manifest=MANIFEST, compute=compute.run)
