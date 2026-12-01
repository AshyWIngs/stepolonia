-- +goose Up
-- <embedded UI catalog update>

-- +goose Down
-- Guarded Down removes the entire installation schema. Sealed site revisions
-- and their copied keys and texts are removed with 00002.
DELETE FROM public.initial_ui_messages
WHERE message_key IN (
    'admin.home_curation_automatic',
    'admin.home_curation_manual',
    'admin.home_curation_add',
    'admin.home_curation_remove',
    'admin.home_curation_move_up',
    'admin.home_curation_move_down',
    'admin.home_curation_unavailable',
    'admin.home_curation_empty',
    'admin.home_curation_mode',
    'admin.home_curation_no_matches',
    'admin.home_curation_more',
    'admin.home_curation_search'
);

DELETE FROM public.ui_message_keys
WHERE message_key IN (
    'admin.home_curation_automatic',
    'admin.home_curation_manual',
    'admin.home_curation_add',
    'admin.home_curation_remove',
    'admin.home_curation_move_up',
    'admin.home_curation_move_down',
    'admin.home_curation_unavailable',
    'admin.home_curation_empty',
    'admin.home_curation_mode',
    'admin.home_curation_no_matches',
    'admin.home_curation_more',
    'admin.home_curation_search'
);
