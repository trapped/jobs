package find

import (
	"testing"

	"github.com/trapped/jobs/internal/core"
)

func TestSpecificVacancyRequired(t *testing.T) {
	ad := Ad{Job: core.Listing{URL: "https://job-boards.greenhouse.io/company/jobs/435"}}
	for _, title := range []string{"Job", "Early Talent Program", "Anything", "Anything Else", "Everything Else", "Open positions", "Talent Pipeline", "Open Applications", "Future sales openings – account executive", "General Interest - Future Roles", "Application engineer (future opportunities)", "Clinical Team Manager – Talent Pool", "Join Company’s Talent Community!", "Local Investigations Fellowship Expression of Interest", "Candidatura espontánea", "Speculative Application – Engineering", "Payroll – French Speakers Talent Community",
		"Kickstart your Career at Bioptimus", "No Fit Yet? Reach Out Anyway", "Careers@GenerateBiomedicines",
		"Content Accounting Specialist (For Talent Pooling)", "Formulation & Filling Manager - Talent Pooling",
		"Unisciti a Data Masters: Candidatura Aperta", "Unsolicited Job Application",
		"Technicienne en environnement (Banque de candidature - Saison 2027) Montréal",
		"Surveillant·e de travaux en génie civil | Banque de candidatures 2027",
		"Medical Science Liaison (for pooling)", "Technical Support Representative (For Pooling Only)",
		"Activation Specialist (Pooling)", "HR Associate (Pooling Only)", "Counselor (Candidate Pooling)",
		"Customer Service Agent (Active Pooling)", "Sales Representative | Always Pooling & Hiring",
		"Initiative Job Application", "Prospective job application", "NeurIPS 2026 - Job Application",
		"Express interest in future US-based positions", "Data Center Technician – Express Your Interest",
		"Join our Network", "Open Positions for Emerging Talent", "Candidature aperte",
		"Don't see a match? Apply here", "Don’t see what you’re looking for?", "Didn’t find the right position?",
		"Open Role", "Other Positions", "Opportunities", "Job Opportunities", "Join us", "Job Title",
		"AUTOCANDIDATURA", "¿No encontraste tu vacante ideal?", "¿No has encontrado una oferta?",
		"Werde Teil unseres Talentpools für zukünftige EHS Specialists (all genders)",
		"Haven't found a role you're looking for?", "Haven’t found the right job?",
		"Open sollicitatie – Chemicals", "General resume submission", "Bewerberpool", "General submission", "Spontanbewerbung Schweiz – Biopharma Product Testing",
		"Referencia o postulación espontánea", "Test", "Test 3", "Test Job2", "Test requisition", "Demo posting", "API generated job", "Sample job", "Dream Job - Résumé Bank", "Marketing – Contractor Interest Form", "MWNA Events CV Drop",
		"Expression for Interest - Associate Director", "Candidatura spontanea Svizzera", "Future open positions",
		"Experience designer (future contract opportunities)", "一般募集", "Fulfillment Team Member Job Fair December 17",
		"Hiring event — Nov 19th", "Fordham Career Fair x Employer", "Sales job opportunities for German-speaking talent", "Job Seeker FAQ", "No open roles", "Open position", "Intern – do not apply",
		"Bewerbung auf eigene Initiative", "Futura oportunidade – Banco de Talentos", "Banco de Currículos",
		"Artista de compositing – banco de talento para futuras oportunidades", "Avoin hakemus – ympäristö",
		"Spontanansökan • Göteborg", "Spontanansökningar", "Intresseanmälan – processingenjör", "Öppen ansökan",
		"Speculative", "Proactive application", "Åpen søknad", "Voluntary Application", "Work with us", "General Opportunity", "General job opening",
		"Test Technician – Future Opportunity", "Submit your application for future consideration",
		"Sr SharePoint Architect (Future Opportunity)", "Talent", "Senior – Talent Database",
		"General Job Application", "General Internship Application 2027", "General Freelance Applications",
		"General Employment Inquiry", "General Opportunities at 21GRAMS", "General open call for applications",
		"Interested in Working With Us?", "Interested in joining our team?", "We’re always looking for talented people!",
		"Interested in an internship with us? Share your info here!", "Connect with us at ICLR 2026!", "Other Roles", "Submit Your Interest Here! (All Departments)",
		"Join our bench", "Join Our Community", "Dream Job - Commercial Department", "Your Dream Job (Austin, TX)",
		"Copy of (Future Talent) Ramboll is growing its data centers team", "Looking for another scientific role?",
		"Job Posting Template", "Open Call For Founders", "Resume Submission", "Open Roles with Sutherland",
		"Middle East - Future Prospects", "Senior Infrastructure Engineer [Future Opening]", "Let’s keep in touch",
		"Atlanta Hiring Event: Business Development Representative", "Design Intern – Hiring Event with AECOM",
		"Intertek Electrical Career Fair Applicants", "Atlanta Hiring Day", "SGS OPEN HOUSE | DECEMBER",
		"Account Executive 'Evergreen'", "Account Executive (Evergreen)", "[Evergreen] Technical Account Manager",
		"(PIPELINE) Advanced Effects - Buyer", "Med Info Assoc I (Pipeline)", "VP, Pipeline Requisition",
		"General Talents", "Evergreen Principal Candidate Pipeline", "Connect with our team", "Drop a résumé",
		"Register in our candidate data base", "Internship opportunities at Veo – register your CV",
		"No job posted? No problem! Submit your details here", "Seattle – Don’t see your ideal role? Apply here",
		"Still don’t see what you are looking for?", "Archrival Open Job Board", "VON Virtual Job Fair – Nova Scotia",
		"Spontansökan till Orkla Foods Sverige", "AI Trainers Network – Croatian Talent Hub", "AI Trainers Network – Dutch",
		"THALES Railway Talent Programme 2019/20", "Education Specialist – Special Education Teacher 2022–23",
		"General Applications Engineer – Talent Pool", "Summer Talent Program 2019", "Virtual career fair – Ontario",
		"Intern Engineering May 2020 Intake", "Internship in Equipment Engineering Department SMT 2024"} {
		ad.Job.Title = title
		if vacancy(ad) {
			t.Errorf("accepted %q", title)
		}
	}
	for _, title := range []string{"Quotation Engineer", "Talent Acquisition Specialist", "Lead Engineer, Pipeline", "Senior Applications Engineer", "Chemical Process Engineering, Associate", "Interest Rate Trader", "General Manager", "Engineer – Open Source Applications",
		"Test Engineer", "Kickstart your career as an engineer", "Careers Advisor", "Software Engineer, Sandbox Platform", "Test Assignment, Chemical Lab", "Career Fair Coordinator", "Hiring Events Specialist", "Resume Writer", "Career Services Coordinator",
		"AI Engineer, General Intelligence", "French-speaking Talent Acquisition Partner", "Process Engineer – Future Fuels", "Career Start • Quant Developer, Associate", "General Ledger Accountant", "Evergreen Solutions – Lead Developer",
		"Banco de España – Account Executive", "Avdelningschef – grön teknik", "Testingenjör",
		"Applications Engineer", "Ingeniería de procesos – banco de pruebas", "Initiative Manager",
		"Ingeniera de ofertas", "Sales Operations – Talentpooling Software", "Chemical Engineer – Bewerbermanagement",
		"HR Business Partner – Talentos", "Talent Relations Intern", "Linguist – Finnish and Swedish",
		"Proactive Application Support Engineer", "Speculative Design Lead",
		"Talent Pooling Software Engineer", "Open Positions: Customer Service Agents",
		"Process Engineer (Sample Pooling)", "Pooling Engineer", "Laboratory Technician – Specimen Pooling",
		"Network Engineer", "NeurIPS 2026 Research Internship", "Senior Job Application Developer",
		"Banque de France – Ingénieur logiciel", "Process Engineer – Talent Acquisition Systems",
		"General Applications Engineer", "General Application Developer", "General Manager of Finance",
		"Future Talent Program – Mechanical Engineer", "Pipeline Engineer", "We are hiring – Sales Representatives", "Build Your Career as a Technical Estimator",
		"Join our team in Brooklyn – Behavior Technician", "Join our team as a Maintenance Technician", "2027 Private Debt Evergreen Solutions Intern", "Team Lead – Evergreen Product Management",
		"Hiring Event Specialist", "Hiring Day Coordinator", "Open House Manager", "Pipeline Estimator",
		"Senior Engineer, Pipeline Automation", "Virtual Job Fair Coordinator", "Talent Hub Manager", "AI Trainer",
		"Sales Associate – Vegas Talent Hub", "Engineering Talent Program 2027", "Process Engineer ISO 9001:2015",
		"Technical Trainer – Windows Server 2019 / 2022", "Architect – Class 2020/21", "Graduate Talent Program Manager",
		"General Applications Engineer – Polymer Process Technology", "Virtual Job Fair Organizer",
		"Lead Virtual Job Fair Coordinator", "Internship 2024–2035", "Graduate Development Program Manager"} {
		ad.Job.Title = title
		if !vacancy(ad) {
			t.Errorf("hid role %q", title)
		}
	}
	ad.Job.Title = "Process Engineer"
	for _, link := range []string{"https://example.org/careers", "https://example.org/jobs/", "https://example.org/", "https://example.org/jobs/search", "https://example.org/open-positions/"} {
		ad.Job.URL = link
		if vacancy(ad) {
			t.Errorf("accepted index %q", link)
		}
	}
	ad.Job.URL = "https://example.org/careers?gh_jid=3759861"
	if !vacancy(ad) {
		t.Error("hid custom Greenhouse posting")
	}
}

func TestDemoBoards(t *testing.T) {
	for _, s := range []string{"https://jobs.smartrecruiters.com/ClientDemoSandbox255/1234", "https://api.smartrecruiters.com/v1/companies/clientdemosandbox3/postings", "https://jobs.lever.co/leverDemo", "https://jobs.eu.lever.co/leverdemo", "https://job-boards.greenhouse.io/examplecorpsandbox/jobs/10"} {
		if b, ok := discoveredBoard(s); ok {
			t.Error("discovered test feed", b)
		}
		if b, ok := fromURL(s); ok {
			t.Error("manual demo board", b)
		}
	}
	for _, s := range []string{"https://jobs.smartrecruiters.com/DemocracyForward/1234", "https://jobs.lever.co/modemobile", "https://job-boards.greenhouse.io/sandboxx/jobs/10", "https://job-boards.greenhouse.io/thesandbox"} {
		if _, ok := discoveredBoard(s); !ok {
			t.Error("valid board", s)
		}
	}
	for _, b := range Seeds() {
		if !ValidBoard(b) {
			t.Error("invalid seed", b)
		}
	}
}
