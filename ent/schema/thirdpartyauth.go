package schema

import (
	"entgo.io/ent"
	"entgo.io/ent/schema/edge"
	"entgo.io/ent/schema/field"
	"entgo.io/ent/schema/index"
)

// ThirdPartyAuth stores linked SSO / OAuth2 / OIDC / QQ identities for users.
type ThirdPartyAuth struct {
	ent.Schema
}

func (ThirdPartyAuth) Fields() []ent.Field {
	return []ent.Field{
		field.String("provider").
			MaxLen(32),
		field.String("open_id").
			MaxLen(255),
		field.String("union_id").
			MaxLen(255).
			Optional(),
		field.String("display_name").
			MaxLen(255).
			Optional(),
		field.String("avatar").
			MaxLen(512).
			Optional(),
		field.Int("user_id"),
	}
}

func (ThirdPartyAuth) Edges() []ent.Edge {
	return []ent.Edge{
		edge.From("user", User.Type).
			Ref("third_party_auths").
			Field("user_id").
			Unique().
			Required(),
	}
}

func (ThirdPartyAuth) Indexes() []ent.Index {
	return []ent.Index{
		index.Fields("provider", "open_id").Unique(),
		index.Fields("user_id", "provider"),
	}
}

func (ThirdPartyAuth) Mixin() []ent.Mixin {
	return []ent.Mixin{
		CommonMixin{},
	}
}
