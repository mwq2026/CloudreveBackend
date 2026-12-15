package schema

import (
	"entgo.io/ent"
	"entgo.io/ent/dialect"
	"entgo.io/ent/schema/field"
	"entgo.io/ent/schema/index"
)

// GiftCode holds redeemable gift/voucher codes for storage packs, user groups, or credits.
type GiftCode struct {
	ent.Schema
}

func (GiftCode) Fields() []ent.Field {
	return []ent.Field{
		field.String("code").
			MaxLen(64).
			Unique(),
		field.Enum("type").
			Values("storage_pack", "group", "score"),
		field.String("product_id").
			MaxLen(64).
			Optional(),
		field.String("name").
			MaxLen(255).
			Optional(),
		field.Int64("q").
			Default(1),
		field.Bool("used").
			Default(false),
		field.Int("used_by").
			Optional().
			Nillable(),
		field.Time("used_at").
			Optional().
			Nillable().
			SchemaType(map[string]string{
				dialect.MySQL: "datetime",
			}),
		field.Time("expires").
			Optional().
			Nillable().
			SchemaType(map[string]string{
				dialect.MySQL: "datetime",
			}),
	}
}

func (GiftCode) Indexes() []ent.Index {
	return []ent.Index{
		index.Fields("used"),
		index.Fields("type"),
	}
}

func (GiftCode) Mixin() []ent.Mixin {
	return []ent.Mixin{
		CommonMixin{},
	}
}
