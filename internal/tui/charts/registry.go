package charts

// registry lists every chart in the order they are offered to the user.
var registry = []Chart{
	deltaChart{},
	distributionChart{},
	trendChart{},
}
