package store

// Translation groups of catalogue items. Items with the same non-empty
// translation_group are the same content in different languages (the
// built-in question bank installs every question once per language and
// links the copies this way). The group is only a link: every item keeps
// its own scope, review status and versions, and the access rules apply
// to each copy on its own.

import (
	"context"
	"strings"
)

// catalogueTranslationsMigration adds the translation group of catalogue
// items (schema version 22).
var catalogueTranslationsMigration = []string{
	`ALTER TABLE catalogue_items ADD COLUMN translation_group {KEY} NOT NULL DEFAULT ''`,
	`CREATE INDEX catalogue_items_translation ON catalogue_items (translation_group)`,
}

// MaxTranslationGroups bounds the groups looked up in one call (a page of
// search results).
const MaxTranslationGroups = MaxCataloguePage

// Translations returns, for each of the given groups, the items in it
// that q's viewer may see (the other filters of q are ignored), ordered
// by language. Empty groups are skipped.
func (s *Store) Translations(ctx context.Context, q CatalogueQuery, groups []string) (map[string][]*CatalogueItem, error) {
	out := map[string][]*CatalogueItem{}
	var ids []string
	seen := map[string]bool{}
	for _, g := range groups {
		if g != "" && !seen[g] {
			seen[g] = true
			ids = append(ids, g)
		}
	}
	if len(ids) == 0 {
		return out, nil
	}
	if len(ids) > MaxTranslationGroups {
		ids = ids[:MaxTranslationGroups]
	}
	var args []any
	where := []string{q.visibility(&args), inList(`i.translation_group`, ids, &args)}
	rows, err := s.query(ctx, `SELECT `+catItemCols+catItemFrom+` WHERE `+strings.Join(where, ` AND `)+
		` ORDER BY i.translation_group, i.language, i.id`, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		it, err := scanCatalogueItem(rows)
		if err != nil {
			return nil, err
		}
		out[it.TranslationGroup] = append(out[it.TranslationGroup], it)
	}
	return out, rows.Err()
}
