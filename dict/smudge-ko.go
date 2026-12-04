package dict

func init() {
	LiteralSuffixes["ko"] = map[string]bool{"를": true, "을": true}
	SmudgeMaps["ko"] = []SmudgeMap{
		{
			Pattern: "를",
			Replace: " 를",
		},
		{
			Pattern: "로",
			Replace: " 로",
		},
		{
			Pattern: "은",
			Replace: " 은",
		},
		{
			Pattern: "으",
			Replace: " 으",
		},
		{
			Pattern: "을",
			Replace: " 을",
		},
		{
			Pattern: "의",
			Replace: " 의",
		},
		{
			Pattern: "입",
			Replace: " 입",
		},
		{
			Pattern: "이",
			Replace: " 이",
		},
		{
			Pattern: "와",
			Replace: " 와",
		},
		{
			Pattern: "에",
			Replace: " 에",
		},
		{
			Pattern: "는",
			Replace: " 는",
		},
		{
			Pattern: "번",
			Replace: " 번",
		},
		{
			Pattern: "가",
			Replace: " 가",
		},
		{
			Pattern: "개",
			Replace: " 개",
		},
		{
			Pattern: "과",
			Replace: " 과",
		},
	}
}
