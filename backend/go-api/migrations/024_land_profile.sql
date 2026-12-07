-- ============================================================
-- Windowless methodologies, and the first one: the land profile
--
-- Some datasets describe the land, not a period: soil and terrain
-- don't change between seasons. A windowless methodology takes no
-- date range; the API records the snapshot as read on the day it
-- was requested (date_start = date_end = that day), and the
-- sources it read are sealed with their dataset versions.
-- Windowless methodologies can't be time series or combined runs,
-- which are built on windows.
-- ============================================================

ALTER TABLE methodologies
    ADD COLUMN windowless BOOLEAN NOT NULL DEFAULT false;

INSERT INTO methodologies (
    name, slug, version, description,
    index_type, satellite, bands, cloud_mask,
    composite_method, data_start, windowless
)
VALUES (
    'Land profile, iSDAsoil and Copernicus DEM',
    'land-profile',
    '1.0.0',
    'Topsoil (0-20 cm) pH, organic carbon, total nitrogen and clay from iSDAsoil''s 30 m predictions for Africa, depth to bedrock, and elevation and slope from the Copernicus 30 m elevation model, each averaged over the parcel. The share of the parcel steeper than the steep slope setting shows how much is hard to farm with machines or prone to erosion. Soil values are predictions from 2001-2017 field samples, not measurements of this field.',
    'land_profile', 'isdasoil+copernicus-dem', ARRAY['ph', 'carbon_organic', 'nitrogen_total', 'clay_content', 'bedrock_depth', 'DEM'], NULL,
    'mean', '2000-01-01', true
);

INSERT INTO measurement_types (name, slug, unit, description)
VALUES
    ('Soil pH',              'soil_ph',             'pH',   'Mean topsoil (0-20 cm) pH over the parcel; below 5.5 is acidic enough to limit most crops.'),
    ('Soil organic carbon',  'soil_organic_carbon', 'g/kg', 'Mean topsoil (0-20 cm) organic carbon over the parcel.'),
    ('Soil nitrogen',        'soil_nitrogen',       'g/kg', 'Mean topsoil (0-20 cm) total nitrogen over the parcel.'),
    ('Clay',                 'soil_clay_pct',       '%',    'Mean topsoil (0-20 cm) clay content over the parcel.'),
    ('Depth to bedrock',     'bedrock_depth_cm',    'cm',   'Mean depth to bedrock over the parcel, up to 200 cm.'),
    ('Elevation',            'elevation_m',         'm',    'Mean elevation over the parcel, above sea level.'),
    ('Mean slope',           'slope_mean_deg',      '°',    'Mean slope over the parcel.'),
    ('Steep ground',         'slope_steep_pct',     '%',    'Share of the parcel steeper than the steep slope setting.');

INSERT INTO methodology_measurements (methodology_id, measurement_type_id, position)
SELECT m.id, mt.id, x.position
FROM (VALUES
    ('soil_ph',             1),
    ('soil_organic_carbon', 2),
    ('soil_nitrogen',       3),
    ('soil_clay_pct',       4),
    ('bedrock_depth_cm',    5),
    ('elevation_m',         6),
    ('slope_mean_deg',      7),
    ('slope_steep_pct',     8)
) AS x(measurement, position)
JOIN methodologies m ON m.slug = 'land-profile' AND m.version = '1.0.0'
JOIN measurement_types mt ON mt.slug = x.measurement;

INSERT INTO methodology_parameters (methodology_id, name, label, type, min_value, max_value, default_value)
SELECT m.id, 'steep_slope_deg', 'Steep slope (degrees)', 'number', 2, 45, 15
FROM methodologies m
WHERE m.slug = 'land-profile' AND m.version = '1.0.0';
