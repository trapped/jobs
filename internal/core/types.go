// Package core defines the data that can cross a Jobs boundary.
// Application state never lives in a model transcript or a browser session.
package core

type Candidate struct {
	Name        string `json:"name" minLength:"1" maxLength:"90"`
	Headline    string `json:"headline" maxLength:"160"`
	Home        string `json:"home" maxLength:"120"`
	Skills      string `json:"skills" maxLength:"500"`
	Facts       string `json:"facts" maxLength:"8000"`
	Email       string `json:"email" maxLength:"200"`
	Phone       string `json:"phone" maxLength:"45"`
	Preferences string `json:"preferences" maxLength:"1000"`
}

type Board struct {
	Provider string `json:"provider" enum:"greenhouse,lever,lever-eu,ashby,workable,smartrecruiters,gem,workday,successfactors,oracle,prospective,recruitee,breezy,jobvite,eures,tech,yc,rippling,bamboohr,comeet,pinpoint,jazzhr,kula,freshteam,manatal,deel,recruiterflow,paylocity,trakstar,screenloop,join,jobscore,dover,lucca,pyjama,omnihr,moka,talentio,greeting,werecruit,homerun,humi,feishu,hibob,icims,employmenthero,keka,zoho,polymer,trinethire,adp,inhire,needle,hiringthing,ripplingats,employer,teamtailor,phenom,personio,factorial,atom,careers"`
	Slug     string `json:"slug" pattern:"^[a-zA-Z0-9][a-zA-Z0-9_. -]{0,119}$"`
	Name     string `json:"name,omitempty" maxLength:"120"`
}

type Filter struct {
	Name       string `json:"name,omitempty" maxLength:"70"`
	TitleOnly  bool   `json:"titleOnly,omitempty"`
	TitleAny   string `json:"titleAny,omitempty" maxLength:"250"`
	OnlyBoards bool   `json:"onlyBoards,omitempty"`
	Portfolio  string `json:"portfolio,omitempty" maxLength:"50"`

	Exact          bool   `json:"exact,omitempty"`
	Role           string `json:"role" minLength:"1" maxLength:"1200"`
	Location       string `json:"location" maxLength:"120"`
	StrictLocation bool   `json:"strictLocation,omitempty"`
	Regions        string `json:"regions,omitempty" maxLength:"180"`
	Work           string `json:"work" enum:"any,remote,hybrid,onsite"`
	Contract       string `json:"contract" enum:"any,full-time,part-time,contract,internship,temporary"`
	Require        string `json:"require" maxLength:"360"`
	Prefer         string `json:"prefer" maxLength:"360"`
	Exclude        string `json:"exclude" maxLength:"360"`
	Currency       string `json:"currency" enum:"EUR,USD,GBP,CAD,AUD,CHF,INR,JPY,BRL,PLN,SEK,NOK,DKK,MXN,SGD"`
	Salary         int    `json:"salary" minimum:"0" maximum:"1000000000"`
	Cadence        string `json:"cadence" enum:"manual,daily,weekly"`

	Boards []Board `json:"boards" maxItems:"64"`
	Assist bool    `json:"assist"`
}

type Pay struct {
	// A quote can have a printed symbol without a confirmed ISO currency.
	// Only read-time description analysis supplies this field.
	Symbol   string `json:"symbol,omitempty" enum:"$"`
	Low      int    `json:"low" minimum:"0" maximum:"1000000000"`
	High     int    `json:"high" minimum:"0" maximum:"1000000000"`
	Currency string `json:"currency" maxLength:"3"`
	Period   string `json:"period" enum:"unknown,year,month,hour,day,week"`
}

type SalaryBand struct {
	Label string `json:"label" maxLength:"150"`
	Pay   Pay    `json:"pay"`
}

type Listing struct {
	Areas       string       `json:"areas,omitempty" maxLength:"2500"`
	Bands       []SalaryBand `json:"bands,omitempty" maxItems:"30"`
	Title       string       `json:"title" minLength:"1" maxLength:"300"`
	Company     string       `json:"company" maxLength:"180"`
	Location    string       `json:"location" maxLength:"300"`
	URL         string       `json:"url" minLength:"8" maxLength:"2048"`
	Description string       `json:"description" maxLength:"24000"`
	Work        string       `json:"work" enum:"unknown,remote,hybrid,onsite"`
	Contract    string       `json:"contract" enum:"unknown,full-time,part-time,contract,internship,temporary"`
	Pay         Pay          `json:"pay"`
	Published   string       `json:"published" maxLength:"40"`
	Expires     string       `json:"expires,omitempty" maxLength:"10"`
}

type Fit struct {
	AnnualLow      int      `json:"annualLow,omitempty" minimum:"0" maximum:"1000000000"`
	PreferredTitle bool     `json:"preferredTitle,omitempty"`
	RoleHit        bool     `json:"roleHit,omitempty"`
	LocationHit    string   `json:"locationHit,omitempty" maxLength:"120"`
	RegionHit      string   `json:"regionHit,omitempty" maxLength:"180"`
	Score          int      `json:"score"`
	Reasons        []string `json:"reasons"`
	Unknown        []string `json:"unknown"`
	Conflicts      []string `json:"conflicts"`
	Route          string   `json:"route" enum:"local,decisions,responses,review"`
}

type Answer struct {
	Question string `json:"question" minLength:"1" maxLength:"600"`
	Value    string `json:"value" maxLength:"4000"`
	Evidence string `json:"evidence" maxLength:"500"`
	Required bool   `json:"required"`
}
type Packet struct {
	Letter   string   `json:"letter" maxLength:"9000"`
	Answers  []Answer `json:"answers" maxItems:"80"`
	Document string   `json:"document" maxLength:"36"`
}
