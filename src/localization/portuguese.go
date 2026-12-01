// Package localization provides translation of field names to Portuguese.
package localization

// PortugueseHeaders maps internal field names to user-friendly Portuguese column headers.
// This is used when writing CSV exports to make them readable for end-users.
var PortugueseHeaders = map[string]string{
	// Identity and metadata
	"id":                 "ID",
	"origin":             "Origem",
	"page":               "Página",
	"position":           "Posição",
	"listing_url":        "Link do Anúncio",
	"cover_image":        "Imagem Principal",
	"quintoandar_origin": "Origem no QuintoAndar",

	// Location
	"address":       "Endereço",
	"neighbourhood": "Bairro",
	"region_name":   "Região",
	"city":          "Cidade",

	// Core attributes
	"type":           "Tipo",
	"area":           "Área (m²)",
	"bedrooms":       "Quartos",
	"bathrooms":      "Banheiros",
	"suites":         "Suítes",
	"parking_spaces": "Vagas de Garagem",
	"is_furnished":   "Mobiliado",

	// Pricing
	"sale_price":            "Preço de Venda (R$)",
	"rent":                  "Aluguel Mensal (R$)",
	"total_cost":            "Custo Total (R$)",
	"iptu_plus_condominium": "IPTU + Condomínio (R$)",
	"yield":                 "Rentabilidade (%)",
	"yield_strategy":        "Estratégia de Rentabilidade",

	// Market context
	"for_sale":                  "À Venda",
	"for_rent":                  "Para Alugar",
	"is_primary_market":         "Mercado Primário",
	"active_special_conditions": "Condições Especiais Ativas",
	"visit_status":              "Status de Visita",

	// Development info
	"development_id":         "ID do Empreendimento",
	"development_name":       "Nome do Empreendimento",
	"construction_status":    "Status de Construção",
	"forecast_delivery_date": "Previsão de Entrega",

	// Range info
	"min_price":          "Preço Mínimo (R$)",
	"max_price":          "Preço Máximo (R$)",
	"min_area":           "Área Mínima (m²)",
	"max_area":           "Área Máxima (m²)",
	"min_bedrooms":       "Quartos Mínimos",
	"max_bedrooms":       "Quartos Máximos",
	"min_parking_spaces": "Vagas Mínimas",
	"max_parking_spaces": "Vagas Máximas",

	// Categorization
	"listing_tags":  "Tags",
	"categories":    "Categorias",
	"installations": "Instalações",
	"amenities":     "Comodidades",

	// Descriptions
	"short_sale_description": "Descrição - Venda",
	"short_rent_description": "Descrição - Aluguel",

	// Images
	"image_list":         "Lista de Imagens",
	"image_caption_list": "Legendas das Imagens",

	// Raw JSON (source) fields - for backward compatibility
	"coverImage":              "Imagem Principal",
	"regionName":              "Região",
	"parkingSpaces":           "Vagas de Garagem",
	"isFurnished":             "Mobiliado",
	"salePrice":               "Preço de Venda (R$)",
	"totalCost":               "Custo Total (R$)",
	"iptuPlusCondominium":     "IPTU + Condomínio (R$)",
	"yieldStrategy":           "Estratégia de Rentabilidade",
	"forSale":                 "À Venda",
	"forRent":                 "Para Alugar",
	"isPrimaryMarket":         "Mercado Primário",
	"activeSpecialConditions": "Condições Especiais Ativas",
	"visitStatus":             "Status de Visita",
	"developmentId":           "ID do Empreendimento",
	"developmentName":         "Nome do Empreendimento",
	"constructionStatus":      "Status de Construção",
	"forecastDeliveryDate":    "Previsão de Entrega",
	"minPrice":                "Preço Mínimo (R$)",
	"maxPrice":                "Preço Máximo (R$)",
	"minArea":                 "Área Mínima (m²)",
	"maxArea":                 "Área Máxima (m²)",
	"minBedrooms":             "Quartos Mínimos",
	"maxBedrooms":             "Quartos Máximos",
	"minParkingSpaces":        "Vagas Mínimas",
	"maxParkingSpaces":        "Vagas Máximas",
	"listingTags":             "Tags",
	"shortSaleDescription":    "Descrição - Venda",
	"shortRentDescription":    "Descrição - Aluguel",
	"imageList":               "Lista de Imagens",
	"imageCaptionList":        "Legendas das Imagens",
}

// Header returns the Portuguese header for a given field name.
// If the field is not in the translation map, the original field name is returned.
func Header(fieldName string) string {
	if pt, ok := PortugueseHeaders[fieldName]; ok {
		return pt
	}
	return fieldName
}
