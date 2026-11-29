package usecase

// pageBlocks lists the blocks of each page in order: the template, the
// sub-section title and how many stories its layout holds.
var pageBlocks = map[string][]BlockSpec{
	"home": {
		{Key: "en_home_0", Title: "", Layout: 40, Cards: 27},
		{Key: "en_home_1", Title: "Spotlight", Layout: 1, Cards: 6},
		{Key: "en_home_2", Title: "Opinion", Layout: 35, Cards: 20},
		{Key: "en_home_3", Title: "Feature", Layout: 3, Cards: 12},
		{Key: "en_home_4", Title: "In Case You Missed It", Layout: 15, Cards: 13},
	},
	"news": {
		{Key: "en_news_0", Title: "News", Layout: 16, Cards: 7},
		{Key: "en_news_1", Title: "Politics", Layout: 15, Cards: 13},
		{Key: "en_news_2", Title: "Crime & Justice", Layout: 24, Cards: 10},
		{Key: "en_news_3", Title: "Accidents and Fires", Layout: 36, Cards: 17},
		{Key: "en_news_4", Title: "Governance", Layout: 24, Cards: 10},
		{Key: "en_news_5", Title: "Education", Layout: 35, Cards: 20},
		{Key: "en_news_6", Title: "Technology", Layout: 9, Cards: 8},
		{Key: "en_news_7", Title: "Environment", Layout: 16, Cards: 7},
		{Key: "en_news_8", Title: "World", Layout: 15, Cards: 13},
	},
	"opinion": {
		{Key: "en_opinion_0", Title: "Opinion", Layout: 22, Cards: 8},
		{Key: "en_opinion_1", Title: "Editorial", Layout: 31, Cards: 5},
		{Key: "en_opinion_2", Title: "Views", Layout: 26, Cards: 8},
		{Key: "en_opinion_3", Title: "Interviews", Layout: 31, Cards: 10},
		{Key: "en_opinion_4", Title: "Tribute", Layout: 31, Cards: 10},
	},
	"business": {
		{Key: "en_business_0", Title: "Business", Layout: 11, Cards: 11},
		{Key: "en_business_1", Title: "Economy", Layout: 9, Cards: 8},
		{Key: "en_business_2", Title: "Agriculture", Layout: 31, Cards: 10},
		{Key: "en_business_3", Title: "Industries", Layout: 35, Cards: 20},
	},
	"sports": {
		{Key: "en_sports_0", Title: "Sports", Layout: 9, Cards: 13},
		{Key: "en_sports_1", Title: "Cricket", Layout: 31, Cards: 10},
		{Key: "en_sports_2", Title: "Football", Layout: 31, Cards: 10},
		{Key: "en_sports_3", Title: "Tennis", Layout: 31, Cards: 10},
		{Key: "en_sports_4", Title: "Other Sports", Layout: 31, Cards: 10},
	},
	"lifestyle": {
		{Key: "en_lifestyle_0", Title: "", Layout: 16, Cards: 7},
		{Key: "en_lifestyle_1", Title: "Fashion & Beauty", Layout: 17, Cards: 4},
		{Key: "en_lifestyle_2", Title: "Travel", Layout: 18, Cards: 5},
		{Key: "en_lifestyle_3", Title: "Food & Recipes", Layout: 19, Cards: 5},
		{Key: "en_lifestyle_4", Title: "Health & Fitness", Layout: 20, Cards: 9},
	},
	"culture": {
		{Key: "en_culture_0", Title: "Culture", Layout: 16, Cards: 7},
		{Key: "en_culture_1", Title: "Entertainment", Layout: 4, Cards: 6},
		{Key: "en_culture_2", Title: "Books & Literature", Layout: 18, Cards: 5},
		{Key: "en_culture_3", Title: "Heritage", Layout: 3, Cards: 12},
		{Key: "en_culture_4", Title: "TV & Film", Layout: 30, Cards: 7},
		{Key: "en_culture_5", Title: "Music", Layout: 30, Cards: 7},
		{Key: "en_culture_6", Title: "Theatre & Arts", Layout: 30, Cards: 7},
	},
	"slow-reads": {
		{Key: "en_slow-reads_0", Title: "Slow Reads", Layout: 1, Cards: 5},
		{Key: "en_slow-reads_1", Title: "Slow Reads Special", Layout: 2, Cards: 4},
		{Key: "en_slow-reads_2", Title: "", Layout: 3, Cards: 3},
		{Key: "en_slow-reads_3", Title: "Big Picture", Layout: 2, Cards: 4},
		{Key: "en_slow-reads_4", Title: "Wisdom", Layout: 2, Cards: 4},
		{Key: "en_slow-reads_5", Title: "Unheard Voices", Layout: 4, Cards: 6},
		{Key: "en_slow-reads_6", Title: "Geopolitical Insights", Layout: 2, Cards: 4},
		{Key: "en_slow-reads_7", Title: "", Layout: 3, Cards: 3},
	},
	"sub": {
		{Key: "en_sub_0", Title: "Politics", Layout: 31, Cards: 10},
	},
}
