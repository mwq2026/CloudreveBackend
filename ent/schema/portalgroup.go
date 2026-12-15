package schema

import (
	"entgo.io/ent"
	"entgo.io/ent/schema/edge"
	"entgo.io/ent/schema/field"
)

// PortalGroup holds an admin-curated file group for the File Preview Board.
type PortalGroup struct {
	ent.Schema
}

func (PortalGroup) Fields() []ent.Field {
	return []ent.Field{
		field.String("name").
			NotEmpty().
			MaxLen(128),
		field.String("category").
			Optional().
			MaxLen(64),
		field.String("color").
			Optional().
			MaxLen(32),
		field.String("description").
			Optional().
			MaxLen(512),
		field.String("icon").
			Optional().
			MaxLen(64),
		field.Int("sort_order").
			Default(0),
		field.Bool("enabled").
			Default(true),
	}
}

func (PortalGroup) Edges() []ent.Edge {
	return []ent.Edge{
		edge.To("items", PortalItem.Type),
	}
}

func (PortalGroup) Mixin() []ent.Mixin {
	return []ent.Mixin{
		CommonMixin{},
	}
}
