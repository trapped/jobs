package find

import (
	"fmt"
	"maps"
	"slices"
	"strings"

	"github.com/trapped/jobs/internal/core"
)

// A fund is a membership filter, never the source of a vacancy. Curated
// groups share the same company -> board -> opening relation, with no feed.
type Network struct {
	ID        string `json:"id"`
	Name      string `json:"name"`
	Directory string `json:"directory"`
}

var Networks = []Network{
	{"tech", "Big tech", ""},
	{"frontier", "Frontier AI labs", ""},
	{"swiss", "Swiss tech", ""},
	{"yc", "Y Combinator", "https://www.ycombinator.com/companies"},
	{"a16z", "Andreessen Horowitz (a16z)", "https://a16z.com/portfolio/"},
	{"twoonefifty", "2150", "https://jobs.2150.vc/companies"},
	{"threeonefour", "3one4 Capital", "https://jobs.3one4capital.com/companies"},
	{"fivehundred", "500 Global", "https://500.co/portfolio"},
	{"fiveam", "5AM Ventures", "https://5amventures.com/portfolio/"},
	{"sixfourfive", "645 Ventures", "https://jobs.645ventures.com/companies"},
	{"eightvc", "8VC", "https://jobs.8vc.com/companies"},
	{"csx", "a16z CSX", "https://a16zfrontier.com/accelerator/"},
	{"speedrun", "a16z Speedrun", "https://speedrun.a16z.com/companies"},
	{"accel", "Accel", "https://jobs.accel.com/companies"},
	{"acme", "ACME Capital", "https://jobs.acme.vc/companies"},
	{"acrew", "Acrew Capital", "https://www.acrewcapital.com/companies"},
	{"avp", "Advance Venture Partners", "https://jobs.avp.vc/companies"},
	{"airtree", "Airtree", "https://jobs.airtree.vc/companies"},
	{"aldrich", "Aldrich Capital Partners", "https://careers.aldrichcap.com/companies"},
	{"alkeon", "Alkeon Capital", "https://jobs.alkeon.com/companies"},
	{"anthemis", "Anthemis Group", "https://jobs.anthemis.com/companies"},
	{"antler", "Antler", "https://www.antler.co/portfolio"},
	{"asabys", "Asabys Partners", "https://asabys.com/portfolio/"},
	{"atone", "At One Ventures", "https://jobs.atoneventures.com/companies"},
	{"atlasventure", "Atlas Venture", "https://atlasventure.com/portfolio/"},
	{"atomico", "Atomico", "https://careers.atomico.com/companies"},
	{"bcapital", "B Capital", "https://jobs.b.capital/companies"},
	{"bain", "Bain Capital Ventures", "https://baincapitalventures.com/portfolio/"},
	{"balderton", "Balderton Capital", "https://careers.balderton.com/companies"},
	{"basisset", "Basis Set", "https://jobs.basisset.com/companies"},
	{"battery", "Battery Ventures", "https://jobs.battery.com/companies"},
	{"bvp", "Bessemer Venture Partners", "https://www.bvp.com/portfolio"},
	{"blackbird", "Blackbird", "https://jobs.blackbird.vc/companies"},
	{"blindspot", "Blindspot", "https://blindspot.getro.com/companies"},
	{"blockchain", "Blockchain Capital", "https://jobs.blockchaincapital.com/companies"},
	{"blueventure", "Blue Venture Fund", "https://jobs.blueventurefund.com/companies"},
	{"blumberg", "Blumberg Capital", "https://careers.blumbergcapital.com/companies"},
	{"blume", "Blume Ventures", "https://blume.vc/startups"},
	{"bivfund", "Boehringer Ingelheim Venture Fund", "https://www.boehringer-ingelheim-venture.com/portfolio"},
	{"breakout", "Breakout Ventures", "https://jobs.breakout.vc/companies"},
	{"bev", "Breakthrough Energy Ventures", "https://bevjobs.breakthroughenergy.org/companies"},
	{"byfounders", "byFounders", "https://jobs.byfounders.vc/companies"},
	{"canaan", "Canaan", "https://www.canaan.com/companies"},
	{"capitalfactory", "Capital Factory", "https://jobs.capitalfactory.com/companies"},
	{"capone", "Capital One Ventures", "https://capitaloneventures.com/portfolio"},
	{"capitalg", "CapitalG", "https://capitalg.com/portfolio/"},
	{"cherry", "Cherry Ventures", "https://talent.cherry.vc/companies"},
	{"ciscoinvest", "Cisco Investments", "https://www.ciscoinvestments.com/portfolio"},
	{"coatue", "Coatue", "https://www.coatue.com/portfolio"},
	{"cofounders", "Cofounders Capital", "https://cofounderscapital.getro.com/companies"},
	{"coinbase", "Coinbase Ventures", "https://coinbase.getro.com/companies"},
	{"lift", "Comcast LIFT Labs", "https://lift.comcast.com/portfolio/"},
	{"comcast", "Comcast Ventures", "https://comcastventures.com/portfolio/"},
	{"ctinnovations", "Connecticut Innovations", "https://careers.ctinnovations.com/companies"},
	{"contrary", "Contrary", "https://contrary.com/companies"},
	{"costanoa", "Costanoa Ventures", "https://jobs.costanoavc.com/companies"},
	{"craft", "Craft Ventures", "https://jobs.craftventures.com/companies"},
	{"creandum", "Creandum", "https://careers.creandum.com/companies"},
	{"crv", "CRV", "https://www.crv.com/companies"},
	{"dawn", "Dawn Capital", "https://jobs.dawncapital.com/companies"},
	{"dcvc", "DCVC", "https://jobs.dcvc.com/companies"},
	{"decisive", "Decisive Point", "https://jobs.decisivepoint.com/companies"},
	{"dellcapital", "Dell Technologies Capital", "https://www.delltechnologiescapital.com/companies"},
	{"drive", "Drive Capital", "https://jobs.drivecapital.com/companies"},
	{"earlybird", "Earlybird", "https://jobs.earlybird.com/companies"},
	{"elemental", "Elemental Impact", "https://jobs.elementalimpact.com/companies"},
	{"elevate", "Elevate Ventures", "https://jobs.elevateventures.com/companies"},
	{"efstartup", "Entrepreneur First", "https://portfolio.joinef.com/companies"},
	{"fprime", "F-Prime Capital", "https://jobs.fprimecapital.com/companies"},
	{"felicis", "Felicis", "https://www.felicis.com/portfolio"},
	{"fin", "Fin Capital", "https://jobs.fin.capital/companies"},
	{"first-round", "First Round Capital", "https://www.firstround.com/companies"},
	{"firstmark", "FirstMark", "https://jobs.firstmark.com/companies"},
	{"flagship", "Flagship Pioneering", "https://www.flagshippioneering.com/companies"},
	{"foothill", "Foothill Ventures", "https://jobs.foothill.ventures/companies"},
	{"forerunner", "Forerunner Ventures", "https://www.forerunnerventures.com/investments"},
	{"founders-fund", "Founders Fund", "https://foundersfund.com/portfolio/"},
	{"foundry", "Foundry", "https://jobs.foundry.vc/companies"},
	{"frazier", "Frazier Healthcare Partners", "https://www.frazierhealthcare.com/portfolio/"},
	{"freestyle", "Freestyle Capital", "https://freestyle.vc/companies"},
	{"g2", "G2 Venture Partners", "https://jobs.g2vp.com/companies"},
	{"gaingels", "Gaingels", "https://jobs.gaingels.com/companies"},
	{"galvanize", "Galvanize Climate Solutions", "https://portcojobs.galvanizeclimate.com/companies"},
	{"generalatlantic", "General Atlantic", "https://www.generalatlantic.com/investments/"},
	{"generalcatalyst", "General Catalyst", "https://jobs.generalcatalyst.com/companies"},
	{"goodwater", "Goodwater Capital", "https://portfoliojobs.goodwatercap.com/companies"},
	{"greycroft", "Greycroft", "https://jobs.greycroft.com/companies"},
	{"greylock", "Greylock", "https://greylock.com/portfolio/"},
	{"grove", "Grove Ventures", "https://careers.grovevc.com/companies"},
	{"gv", "GV", "https://www.gv.com/portfolio"},
	{"hetz", "Hetz Ventures", "https://careers.hetz.vc/companies"},
	{"htgf", "High-Tech Gründerfonds (HTGF)", "https://www.htgf.de/en/portfolio/"},
	{"hv", "HV Capital", "https://jobs.hvcapital.com/companies"},
	{"illuminate", "Illuminate Financial", "https://jobs.illuminatefinancial.com/companies"},
	{"index", "Index Ventures", "https://www.indexventures.com/companies/"},
	{"industrious", "Industrious Ventures", "https://jobs.industrious.vc/companies"},
	{"initialized", "Initialized Capital", "https://initialized.com/portfolio"},
	{"insight", "Insight Partners", "https://jobs.insightpartners.com/companies"},
	{"intelcapital", "Intel Capital", "https://www.intelcapital.com/portfolio/"},
	{"inveready", "Inveready", "https://inveready.com/portfolio/"},
	{"israelforum", "Israel VC Forum", "https://israelvcforum.getro.com/companies"},
	{"ivp", "IVP", "https://www.ivp.com/portfolio/"},
	{"javelin", "Javelin Venture Partners", "https://careers.javelinvp.com/companies"},
	{"jetblue", "JetBlue Ventures", "https://careers.jetblueventures.com/companies"},
	{"jme", "JME Ventures", "https://www.jme.vc/"},
	{"jungle", "Jungle Ventures", "https://jungle.vc/portfolio"},
	{"kfund", "K Fund", "https://www.kfund.vc/"},
	{"kalaari", "Kalaari Capital", "https://kalaari.com/portfolio"},
	{"kapor", "Kapor Capital", "https://jobs.kaporcapital.com/companies"},
	{"kaszek", "Kaszek", "https://kaszek.com/Companies/"},
	{"khosla", "Khosla Ventures", "https://jobs.khoslaventures.com/companies"},
	{"kindred", "Kindred Capital", "https://jobs.kindredcapital.vc/companies"},
	{"kleiner", "Kleiner Perkins", "https://www.kleinerperkins.com/partnerships/"},
	{"kompas", "KOMPAS VC", "https://careers.kompas.vc/companies"},
	{"lafamiglia", "La Famiglia", "https://www.lafamiglia.vc/founders"},
	{"launch", "LaunchCapital", "https://jobs.launchcapital.com/companies"},
	{"leadedge", "Lead Edge Capital", "https://jobs.leadedge.com/companies"},
	{"lightrock", "Lightrock", "https://careers.lightrock.com/companies"},
	{"lightspeed", "Lightspeed Venture Partners", "https://www.lsvp.com/companies"},
	{"lightstone", "Lightstone Ventures", "https://www.lightstonevc.com/"},
	{"lux", "Lux Capital", "https://jobs.luxcapital.com/companies"},
	{"mventures", "M Ventures", "https://www.m-ventures.com/portfolio"},
	{"m12", "M12 (Microsoft)", "https://m12.vc/portfolio/"},
	{"madrona", "Madrona", "https://jobs.madrona.com/companies"},
	{"matrix", "Matrix", "https://matrix.vc/"},
	{"matter", "Matter Venture Partners", "https://jobs.mattervp.com/companies"},
	{"mayfield", "Mayfield", "https://mayfield.getro.com/companies"},
	{"medtech", "MedTech Innovator", "https://jobs.medtechinnovator.org/companies"},
	{"menlo", "Menlo Ventures", "https://jobs.menlovc.com/companies"},
	{"meritech", "Meritech Capital", "https://www.meritechcapital.com/companies"},
	{"mubadala", "Mubadala Capital", "https://www.mubadalacapital.ae/portfolio"},
	{"munichre", "Munich Re Ventures", "https://portfoliojobs.munichreventures.com/companies"},
	{"nauta", "Nauta Capital", "https://www.nautacapital.com/portfolio"},
	{"necessary", "Necessary Ventures", "https://jobs.necessary.vc/companies"},
	{"nea", "New Enterprise Associates", "https://www.nea.com/portfolio"},
	{"nextview", "NextView Ventures", "https://jobs.nextview.vc/companies"},
	{"nexusvp", "Nexus Venture Partners", "https://www.nexusvp.com/companies"},
	{"nfx", "NFX", "https://jobs.nfx.com/companies"},
	{"northzone", "Northzone", "https://northzone.com/portfolio"},
	{"norwest", "Norwest", "https://www.norwest.com/companies/"},
	{"notable", "Notable Capital", "https://www.notablecap.com/companies"},
	{"nventures", "NVentures (NVIDIA)", "https://www.nventures.ai/portfolio"},
	{"octopus", "Octopus Ventures", "https://talent.octopusventures.com/companies"},
	{"openaifund", "OpenAI Startup Fund", "https://www.openai.fund/news/introducing-our-first-investments"},
	{"orbimed", "OrbiMed", "https://www.orbimed.com/portfolio/"},
	{"overture", "Overture", "https://jobs.overture.vc/companies"},
	{"panoramic", "Panoramic Ventures", "https://jobs.panoramic.vc/companies"},
	{"pantera", "Pantera Capital", "https://jobs.panteracapital.com/companies"},
	{"partech", "Partech", "https://portfoliojobs.partechpartners.com/companies"},
	{"passion", "Passion Capital", "https://passioncapital.com/fund-portfolio/"},
	{"peakxv", "Peak XV Partners", "https://www.peakxv.com/our-companies"},
	{"pear", "Pear VC", "https://pear.vc/companies/"},
	{"pointnine", "Point Nine", "https://jobs.pointnine.com/companies"},
	{"point72", "Point72 Ventures", "https://p72.vc/portfolio/"},
	{"polychain", "Polychain Capital", "https://jobs.polychain.capital/companies"},
	{"powerhouse", "Powerhouse Ventures", "https://careers.powerhouse-ventures.co/companies"},
	{"prosus", "Prosus Ventures", "https://www.prosus.com/prosus-ventures"},
	{"qed", "QED Investors", "https://careers.qedinvestors.com/companies"},
	{"qualcommventures", "Qualcomm Ventures", "https://www.qualcommventures.com/portfolio/"},
	{"racapital", "RA Capital Management", "https://www.racap.com/portfolio"},
	{"radian", "Radian Capital", "https://careers.radiancapital.com/companies"},
	{"radical", "Radical Ventures", "https://radical.getro.com/companies"},
	{"reach", "Reach Capital", "https://jobs.reachcapital.com/companies"},
	{"redpoint", "Redpoint Ventures", "https://www.redpoint.com/companies/"},
	{"rev1", "Rev1 Ventures", "https://jobs.rev1ventures.com/companies"},
	{"riverpark", "RiverPark Ventures", "https://jobs.riverparkvc.com/companies"},
	{"rocheventures", "Roche Venture Fund", "https://www.roche.com/venturefund/venturefund-portfolio"},
	{"rubio", "Rubio", "https://rubio.getro.com/companies"},
	{"s3vc", "S3 Ventures", "https://jobs.s3vc.com/companies"},
	{"s32", "S32", "https://s32.getro.com/companies"},
	{"salesforce", "Salesforce Ventures", "https://salesforceventures.com/companies/"},
	{"samaipata", "Samaipata", "https://samaipata.getro.com/companies"},
	{"samsungnext", "Samsung Next", "https://www.samsungnext.com/portfolio"},
	{"sanofiventures", "Sanofi Ventures", "https://www.sanofiventures.com/portfolio/index.html"},
	{"sapphire", "Sapphire Ventures", "https://jobs.sapphireventures.com/companies"},
	{"seedcamp", "Seedcamp", "https://talent.seedcamp.com/companies"},
	{"seedrocket", "SeedRocket", "https://www.seedrocket.com/startups/startups-aceleradas/"},
	{"sequoia", "Sequoia Capital", "https://sequoiacap.com/our-companies/"},
	{"sierra", "Sierra Ventures", "https://careers.sierraventures.com/companies"},
	{"signal", "SignalFire", "https://jobs.signalfire.com/companies"},
	{"silverlake", "Silver Lake", "https://www.silverlake.com/portfolio/"},
	{"sofinnova", "Sofinnova Partners", "https://sofinnovapartners.com/portfolio"},
	{"softbank", "SoftBank Vision Fund", "https://visionfund.com/portfolio"},
	{"soma", "Soma Capital", "https://jobs.somacap.com/companies"},
	{"sorenson", "Sorenson Capital", "https://careers.sorensoncap.com/companies"},
	{"sosv", "SOSV", "https://sosv.com/portfolio/"},
	{"spark", "Spark Capital", "https://www.sparkcapital.com/companies"},
	{"speedinvest", "Speedinvest", "https://careers.speedinvest.com/companies"},
	{"squarepeg", "Square Peg", "https://squarepeg.getro.com/companies"},
	{"stellaris", "Stellaris Venture Partners", "https://www.stellarisvp.com/portfolio"},
	{"surge", "Surge", "https://jobs.surgeahead.com/companies"},
	{"svangel", "SV Angel", "https://jobs.svangel.com/companies"},
	{"tcv", "Technology Crossover Ventures", "https://portfoliojobs.tcv.com/companies"},
	{"techstars", "Techstars", "https://jobs.techstars.com/companies"},
	{"theventurecity", "TheVentureCity", "https://www.theventure.city/companies"},
	{"thrive", "Thrive Capital", "https://jobs.thrivecap.com/companies"},
	{"tlv", "TLV Partners", "https://jobs.tlv.partners/companies"},
	{"trinity", "Trinity Ventures", "https://jobs.trinityventures.com/companies"},
	{"trueventures", "True Ventures", "https://jobs.trueventures.com/companies"},
	{"tusk", "Tusk Venture Partners", "https://jobs.tusk.vc/companies"},
	{"uncork", "Uncork Capital", "https://jobs.uncorkcapital.com/companies"},
	{"usv", "Union Square Ventures", "https://www.usv.com/portfolio"},
	{"toronto", "University of Toronto Entrepreneurship", "https://jobs.entrepreneurs.utoronto.ca/companies"},
	{"upfront", "Upfront Ventures", "https://jobs.upfront.com/companies"},
	{"valo", "Valo Ventures", "https://valoventures.getro.com/companies"},
	{"valorcapital", "Valor Capital Group", "https://valorcapitalgroup.com/companies/"},
	{"vertexhc", "Vertex Ventures HC", "https://jobs.vertexventureshc.com/companies"},
	{"vertexil", "Vertex Ventures Israel", "https://jobs.vertexventures.co.il/companies"},
	{"viola", "Viola Group", "https://careers.viola-group.com/companies"},
	{"vsquared", "Vsquared Ventures", "https://vsquared.getro.com/companies"},
	{"vuvp", "VU Venture Partners", "https://jobs.vuventurepartners.com/companies"},
	{"walden", "Walden Catalyst", "https://waldencatalyst.com/portfolio"},
	{"wing", "Wing Venture Capital", "https://careers.wing.vc/companies"},
	{"workdayventures", "Workday Ventures", "https://ventures.workday.com/en-us/partner-companies.html"},
	{"ysios", "Ysios Capital", "https://ysioscapital.com/our-portfolio/"},
	{"z47", "Z47", "https://www.z47.com/portfolio"},
}

// The combined view is a filter only. It cannot be stored as a membership
// or scheduled as a directory feed.
var PortfolioFilters = slices.Concat([]Network{{ID: "all", Name: "All portfolios"}}, Networks)

func LookupPortfolio(id string) (Network, bool) {
	if id == PortfolioFilters[0].ID {
		return PortfolioFilters[0], true
	}
	return LookupNetwork(id)
}

func LookupNetwork(id string) (Network, bool) {
	for _, n := range Networks {
		if id == n.ID {
			return n, true
		}
	}
	return Network{}, false
}

// EmployerAliases returns a copy for reconciling imported domains.
func EmployerAliases() map[string]string { return maps.Clone(registry.aliases) }

type Member struct {
	Key, Domain, Name, YC string
	Funds                 []string
	Boards, Unassigned    []core.Board
	Probe, Visited        bool
	paylocityID, doverID  string
}

// Some directories reuse the purchaser's homepage for a historical
// investment. Keep the original label and fund visible, but do not probe
// that address or assign the purchaser's jobs to the historical company.
func (m Member) FormerSite() string {
	rest, ok := strings.CutPrefix(m.Key, "@former:")
	if !ok {
		return ""
	}
	site, _, _ := strings.Cut(rest, ":")
	return site
}

func formerKey(site, name string) string { return "@former:" + site + ":" + Hash(name)[:14] }

func RegistryVersion() string { return registry.version }

func Members() ([]Member, error) { return parseMembers(registry.portfolios) }

func parseMembers(portfolioData string) ([]Member, error) {
	if portfolioData == "" {
		return nil, nil
	}
	var members []Member
	seen := map[string]bool{}
	for line := range strings.SplitSeq(portfolioData, "\n") {
		f := strings.Split(line, "\t")
		if len(f) != 6 || len(f[0]) == 0 || seen[f[0]] || f[1] == "" || len([]rune(f[1])) > 120 || f[2] == "" {
			return nil, fmt.Errorf("invalid portfolio record %d", len(members)+1)
		}
		seen[f[0]] = true
		m := Member{Key: f[0], Name: f[1], Funds: strings.Split(f[2], ","), YC: f[3]}
		if !strings.HasPrefix(m.Key, "@") {
			if _, err := Clean("https://" + m.Key + "/"); err != nil || !domain.MatchString(m.Key) {
				return nil, ErrURL
			}
			m.Domain = m.Key
		}
		if site := m.FormerSite(); strings.HasPrefix(m.Key, "@former:") && (!sameEmployer(site, site) || m.Key != formerKey(site, m.Name) || m.YC != "" || f[4] != "" || f[5] != "-") {
			return nil, ErrFeed
		}
		switch f[5] {
		case "+", "*":
			if !sameEmployer(m.Domain, m.Domain) {
				return nil, ErrURL
			}
			m.Probe, m.Visited = true, f[5] == "*"
		case "-":
		default:
			return nil, ErrFeed
		}
		for _, id := range m.Funds {
			if _, ok := LookupNetwork(id); !ok {
				return nil, fmt.Errorf("unknown group in row %d", len(members)+1)
			}
		}
		if m.YC != "" && (!ycSlug.MatchString(m.YC) || !slices.Contains(m.Funds, "yc")) {
			return nil, ErrFeed
		}
		if f[4] != "" {
			for source := range strings.SplitSeq(f[4], ",") {
				source, unassigned := strings.CutPrefix(source, "?")
				provider, handle, _ := strings.Cut(source, ":")
				b := core.Board{Provider: provider, Slug: handle, Name: m.Name}
				if !ValidBoard(b) || provider == "yc" && handle != m.YC {
					return nil, fmt.Errorf("invalid board in row %d", len(members)+1)
				}
				if unassigned {
					b.Name = ""
					m.Unassigned = append(m.Unassigned, b)
				} else {
					m.Boards = append(m.Boards, b)
				}
			}
		}
		members = append(members, m)
	}
	return members, nil
}

// The same requisition may appear in a parent portfolio and a brand
// portfolio. Keep one board and one opening. A shared board needs a specific
// employer label, department, program or named team in the provider's title. The latter
// are matched by portfolio_employer in SQL so cached postings work too.
var sharedBoards = map[string]struct{ source, employer string }{
	"@team:huawei-noah":        {"recruitee:huaweicanada", huaweiNoah},
	"@team:kakao-models":       {"tech:kakao", "Kakao model research"},
	"@team:sk-ax":              {"tech:sk", "SK Telecom A.X"},
	"@team:hyperclova":         {"tech:navercloud", "NAVER HyperCLOVA X"},
	"@team:tencent-hunyuan":    {"tech:tencent", "Tencent Hunyuan"},
	"@team:meta-msl":           {"tech:meta", "Meta Superintelligence Labs"},
	"@team:meta-fair":          {"tech:meta", "Meta FAIR"},
	"@team:amazon-agi":         {"tech:amazon", "Amazon AGI"},
	"@team:amazon-far":         {"tech:amazon", "Amazon Frontier AI & Robotics"},
	"@team:apple-afm":          {"tech:apple", "Apple Foundation Models"},
	"@team:bytedance-seed":     {"tech:bytedance", "ByteDance Seed"},
	"@team:google-research":    {"tech:google", "Google Research"},
	"@team:nvidia-research":    {"tech:nvidia", "NVIDIA Research"},
	"@team:nvidia-nemotron":    {"tech:nvidia", "NVIDIA Nemotron"},
	"@team:microsoft-research": {"tech:microsoft", "Microsoft Research"},
	"@team:databricks-mosaic":  {"greenhouse:databricks", "Databricks Mosaic AI"},
	"@team:snowflake-research": {"ashby:snowflake", "Snowflake AI Research"},
	"deepmind.com":             {"tech:google", "DeepMind"},
	"cscs.ch":                  {"tech:ethz", cscsName},
	"srf.ch":                   {"tech:srgssr", "SRF - Schweizer Radio und Fernsehen"},
	"postfinance.ch":           {"successfactors:job.post.ch", "PostFinance"},
	"rivr.ai":                  {"tech:amazon", "RIVR Technologies AG"},
	"youtube.com":              {"tech:google", "YouTube"},
	"x.ai":                     {"greenhouse:spacex", "SpaceXSI"},
	"x.com":                    {"greenhouse:spacex", "X (SpaceXSI)"},
	"glovoapp.com":             {"smartrecruiters:deliveryhero", "Glovo (Delivery Hero)"},
	"talabat.com":              {"smartrecruiters:deliveryhero", "talabat (Delivery Hero)"},
	"hungerstation.com":        {"smartrecruiters:deliveryhero", "HungerStation (Delivery Hero)"},
	"foodora.com":              {"smartrecruiters:deliveryhero", "foodora (Delivery Hero)"},
	"foodpanda.com":            {"smartrecruiters:deliveryhero", "foodpanda (Delivery Hero)"},
	"pedidosya.com":            {"smartrecruiters:deliveryhero", "PedidosYa (Delivery Hero)"},
	"yemeksepeti.com":          {"smartrecruiters:deliveryhero", "Yemeksepeti (Delivery Hero)"},
	"e-food.gr":                {"smartrecruiters:deliveryhero", "efood (Delivery Hero)"},
	"tabsquare.ai":             {"smartrecruiters:deliveryhero", "Tabsquare (Delivery Hero)"},
}

func BoardEmployer(company string, b core.Board) string {
	if scope, ok := sharedBoards[company]; ok && strings.EqualFold(b.Provider+":"+b.Slug, scope.source) {
		return scope.employer
	}
	return ""
}
