package app

import "time"

const embeddingDimensions = 256

type Cluster struct {
	ID          int64  `json:"id"`
	Name        string `json:"name"`
	Slug        string `json:"slug"`
	Color       string `json:"color"`
	Description string `json:"description"`
}

type Author struct {
	ID        string `json:"id"`
	Username  string `json:"username"`
	AvatarURL string `json:"avatarUrl,omitempty"`
	Bio       string `json:"bio,omitempty"`
}

type Joke struct {
	ID               string    `json:"id"`
	Text             string    `json:"text"`
	Triggers         []string  `json:"triggers"`
	Cluster          Cluster   `json:"cluster"`
	Author           Author    `json:"author"`
	LikesCount       int       `json:"likesCount"`
	FavoritesCount   int       `json:"favoritesCount"`
	CreatedAt        time.Time `json:"createdAt"`
	PosX             float64   `json:"posX"`
	PosY             float64   `json:"posY"`
	PosZ             float64   `json:"posZ"`
	Liked            bool      `json:"liked,omitempty"`
	Favorited        bool      `json:"favorited,omitempty"`
	Relevance        float64   `json:"relevance,omitempty"`
	Embedding        []byte    `json:"-"`
	EmbeddingVersion int       `json:"-"`
	UserID           int64     `json:"-"`
	IsAdult          bool      `json:"isAdult,omitempty"`
}

type User struct {
	ID                  int64     `json:"id"`
	YandexID            string    `json:"yandex_id,omitempty"`
	Email               string    `json:"email,omitempty"`
	Username            string    `json:"username"`
	AvatarURL           string    `json:"avatar_url,omitempty"`
	Bio                 string    `json:"bio,omitempty"`
	Role                string    `json:"role"`
	StandupCredits      int       `json:"standup_credits"`
	OnboardingCompleted bool       `json:"onboarding_completed"`
	BirthDate           *time.Time `json:"-"`
	Age                 int        `json:"age"` // Derived from BirthDate on read; never persisted.
	AgeKnown            bool       `json:"age_known"` // Distinguishes a missing birthday from a known age of zero.
	CreatedAt           time.Time  `json:"created_at"`
}

func (u User) ageAt(today time.Time) (int, bool) {
	return ageFromBirthDate(u.BirthDate, today)
}

func (u User) isAdultAt(today time.Time) bool {
	age, ok := u.ageAt(today)
	return ok && age >= 18
}

func (u User) isAdult() bool {
	return u.isAdultAt(time.Now().UTC())
}

func (u User) canViewAdultJokesAt(today time.Time) bool {
	age, known := u.ageAt(today)
	return !known || age >= 18
}

func (u User) canViewAdultJokes() bool {
	return u.canViewAdultJokesAt(time.Now().UTC())
}

func (u User) withComputedAge(today time.Time) User {
	age, ok := u.ageAt(today)
	u.AgeKnown = ok
	if !ok { u.Age = 0; return u }
	u.Age = age
	return u
}

type SearchResponse struct {
	KeywordResults   []Joke `json:"keyword_results"`
	SemanticResults  []Joke `json:"semantic_results"`
	Results          []Joke `json:"results"`
	Query            string `json:"query"`
	Mode             string `json:"mode"`
	SemanticFallback bool   `json:"semantic_fallback,omitempty"`
}

type JokeInput struct {
	Text     string   `json:"text"`
	Cluster  string   `json:"cluster"`
	Triggers []string `json:"triggers"`
	IsAdult  bool     `json:"is_adult"`
}

type Relation struct {
	UserID int64
	JokeID int64
}

type ImportStatus struct {
	ID        string    `json:"job_id"`
	Filename  string    `json:"filename"`
	Status    string    `json:"status"`
	TotalRows int       `json:"total_rows"`
	Processed int       `json:"processed_rows"`
	Error     string    `json:"error,omitempty"`
	CreatedAt time.Time `json:"created_at"`
}

type StandupScript struct {
	ID            string    `json:"id"`
	UserID        int64     `json:"-"`
	Story         string    `json:"story"`
	Style         string    `json:"style"`
	JokeIDs       []string  `json:"joke_ids"`
	GeneratedText string    `json:"generated_text"`
	IsDraft       bool      `json:"is_draft"`
	CreatedAt     time.Time `json:"created_at"`
	UpdatedAt     time.Time `json:"updated_at"`
}
