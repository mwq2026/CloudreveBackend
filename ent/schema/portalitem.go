package schema

import (
	"entgo.io/ent"
	"entgo.io/ent/schema/edge"
	"entgo.io/ent/schema/field"
	"entgo.io/ent/schema/index"
)

// PortalItem binds an uploaded Cloudreve File into a PortalGroup for preview/download.
type PortalItem struct {
	ent.Schema
}

func (PortalItem) Fields() []ent.Field {
	return []ent.Field{
		field.Int("group_id"),
		field.Int("file_id"),
		field.String("display_name").
			Optional().
			MaxLen(255),
		field.String("description").
			Optional().
			MaxLen(512),
		field.Strings("tags").
			Optional(),
		field.Bool("pinned").
			Default(false),
		field.Int("views").
			Default(0),
		field.Int("sort_order").
			Default(0),
		field.Bool("allow_download").
			Default(true),
	}
}

func (PortalItem) Edges() []ent.Edge {
	return []ent.Edge{
		edge.From("group", PortalGroup.Type).
			Ref("items").
			Field("group_id").
			Unique().
			Required(),
		edge.From("file", File.Type).
			Ref("portal_items").
			Field("file_id").
			Unique().
			Required(),
	}
}

func (PortalItem) Indexes() []ent.Index {
	return []ent.Index{
		index.Fields("group_id", "file_id").Unique(),
	}
}

func (PortalItem) Mixin() []ent.Mixin {
	return []ent.Mixin{
		CommonMixin{},
	}
}
