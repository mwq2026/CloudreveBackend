package schema

import (
	"entgo.io/ent"
	"entgo.io/ent/dialect"
	"entgo.io/ent/schema/edge"
	"entgo.io/ent/schema/field"
	"entgo.io/ent/schema/index"
	"github.com/cloudreve/Cloudreve/v4/inventory/types"
)

// Order holds the schema definition for VAS payment orders.
type Order struct {
	ent.Schema
}

func (Order) Fields() []ent.Field {
	return []ent.Field{
		field.String("order_no").
			MaxLen(64).
			Unique(),
		field.Enum("type").
			Values("storage_pack", "group", "score", "share"),
		field.String("method").
			MaxLen(32).
			Default("points"),
		field.String("product_id").
			MaxLen(64).
			Optional(),
		field.String("name").
			MaxLen(255),
		field.Int("num").
			Default(1),
		field.Int64("price").
			Default(0),
		field.String("currency").
			MaxLen(16).
			Default("CNY"),
		field.Enum("status").
			Values("unpaid", "paid", "fulfilled", "canceled", "failed").
			Default("unpaid"),
		field.Int("user_id"),
		field.Time("paid_at").
			Optional().
			Nillable().
			SchemaType(map[string]string{
				dialect.MySQL: "datetime",
			}),
		field.JSON("props", &types.OrderProps{}).
			Default(&types.OrderProps{}).
			Optional(),
	}
}

func (Order) Edges() []ent.Edge {
	return []ent.Edge{
		edge.From("user", User.Type).
			Ref("orders").
			Field("user_id").
			Unique().
			Required(),
	}
}

func (Order) Indexes() []ent.Index {
	return []ent.Index{
		index.Fields("user_id", "status"),
		index.Fields("status"),
	}
}

func (Order) Mixin() []ent.Mixin {
	return []ent.Mixin{
		CommonMixin{},
	}
}
