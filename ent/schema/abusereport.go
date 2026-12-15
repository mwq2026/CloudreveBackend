package schema

import (
	"entgo.io/ent"
	"entgo.io/ent/schema/field"
	"entgo.io/ent/schema/index"
)

// AbuseReport holds user-submitted abuse / DMCA / illegal content reports.
type AbuseReport struct {
	ent.Schema
}

func (AbuseReport) Fields() []ent.Field {
	return []ent.Field{
		field.Int("category").
			Default(0),
		field.Text("description").
			Optional(),
		field.Enum("target_type").
			Values("share", "file", "user").
			Default("share"),
		field.Int("target_id"),
		field.String("target_name").
			MaxLen(512).
			Optional(),
		field.Int("reporter_id").
			Optional().
			Nillable(),
		field.String("reporter_ip").
			MaxLen(64).
			Optional(),
		field.Enum("status").
			Values("pending", "resolved", "dismissed").
			Default("pending"),
		field.Text("admin_note").
			Optional(),
	}
}

func (AbuseReport) Indexes() []ent.Index {
	return []ent.Index{
		index.Fields("status"),
		index.Fields("target_type", "target_id"),
	}
}

func (AbuseReport) Mixin() []ent.Mixin {
	return []ent.Mixin{
		CommonMixin{},
	}
}
