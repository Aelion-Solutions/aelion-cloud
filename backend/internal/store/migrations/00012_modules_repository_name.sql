-- +goose Up
-- Aelion-Solutions/aelion-cloud-plugins was renamed. Default settings are stored on the
-- first start, so existing installations still have the old name. Other repositories stay.
UPDATE system_settings SET value = 'Aelion-Solutions/aelion-aero-modules'
WHERE key IN ('plugins.signs.githubRepo', 'plugins.party.githubRepo', 'plugins.proxy.githubRepo', 'plugins.npcs.githubRepo')
  AND value = 'Aelion-Solutions/aelion-cloud-plugins';

-- +goose Down
UPDATE system_settings SET value = 'Aelion-Solutions/aelion-cloud-plugins'
WHERE key IN ('plugins.signs.githubRepo', 'plugins.party.githubRepo', 'plugins.proxy.githubRepo', 'plugins.npcs.githubRepo')
  AND value = 'Aelion-Solutions/aelion-aero-modules';
