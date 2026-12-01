-- +goose Up
-- <embedded UI catalog update>

-- +goose Down
-- Guarded Down runs to version zero. Snapshots, including their keys and texts,
-- are removed with the site settings tables in 00002.
DELETE FROM public.initial_ui_messages
WHERE message_key IN (
    'admin.home_intro', 'admin.home_preview', 'admin.home_preview_save',
    'admin.home_preview_incomplete', 'admin.home_open_published'
);

DELETE FROM public.ui_message_keys
WHERE message_key IN (
    'admin.home_intro', 'admin.home_preview', 'admin.home_preview_save',
    'admin.home_preview_incomplete', 'admin.home_open_published'
);
