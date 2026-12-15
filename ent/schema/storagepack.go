package schema

import (
	"time"

	"entgo.io/ent"
	"entgo.io/ent/dialect"
	"entgo.io/ent/schema/edge"
	"entgo.io/ent/schema/field"
	"entgo.io/ent/schema/index"
)

// StoragePack holds purchased/redeemed extra storage capacity packs for users.
type StoragePack struct {
	ent.Schema
}

func (StoragePack) Fields() []ent.Field {
	return []ent.Field{
		field.String("name").
			MaxLen(255),
		field.Time("active_time").
			Default(time.Now).
			SchemaType(map[string]string{
				dialect.MySQL: "datetime",
			}),
		field.Time("expired_time").
			SchemaType(map[string]string{
				dialect.MySQL: "datetime",
			}),
		field.Int64("size").
			Default(0),
		field.Int("user_id"),
	}
}

func (StoragePack) Edges() []ent.Edge {
	return []ent.Edge{
		edge.From("user", User.Type).
			Ref("storage_packs").
			Field("user_id").
			Unique().
			Required(),
	}
}

func (StoragePack) Indexes() []ent.Index {
	return []ent.Index{
		index.Fields("user_id", "expired_time"),
	}
}

func (StoragePack) Mixin() []ent.Mixin {
	return []ent.Mixin{
		CommonMixin{},
	}
}
