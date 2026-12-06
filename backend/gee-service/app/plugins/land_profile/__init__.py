from app.contract import Plugin
from app.plugins.land_profile import compute
from app.plugins.land_profile.manifest import MANIFEST

PLUGIN = Plugin(manifest=MANIFEST, compute=compute.run)
