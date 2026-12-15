package schema

import (
	"entgo.io/ent"
	"entgo.io/ent/schema/edge"
	"entgo.io/ent/schema/field"
	"entgo.io/ent/schema/index"
)

// AuditEvent holds system, user, file, share, and payment audit trail logs.
type AuditEvent struct {
	ent.Schema
}

func (AuditEvent) Fields() []ent.Field {
	return []ent.Field{
		field.Int("event_type"),
		field.Int("user_id").
			Optional().
			Nillable(),
		field.String("user_email").
			MaxLen(128).
			Optional(),
		field.String("ip").
			MaxLen(64).
			Optional(),
		field.String("user_agent").
			MaxLen(512).
			Optional(),
		field.String("target_id").
			MaxLen(128).
			Optional(),
		field.String("target_name").
			MaxLen(512).
			Optional(),
		field.JSON("details", map[string]any{}).
			Optional(),
	}
}

func (AuditEvent) Edges() []ent.Edge {
	return []ent.Edge{
		edge.From("user", User.Type).
			Ref("audit_events").
			Field("user_id").
			Unique(),
	}
}

func (AuditEvent) Indexes() []ent.Index {
	return []ent.Index{
		index.Fields("event_type"),
		index.Fields("user_id"),
		index.Fields("ip"),
	}
}

func (AuditEvent) Mixin() []ent.Mixin {
	return []ent.Mixin{
		CommonMixin{},
	}
}
