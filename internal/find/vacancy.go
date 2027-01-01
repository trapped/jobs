package find

import (
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/trapped/jobs/internal/core"
)

// Exclude applicant databases even when departments, locations or a plausible
// job title precede the invitation. Folded tokens keep "pipeline engineer"
// and "talent acquisition specialist" eligible.
var nonVacancy = regexp.MustCompile(
	// Placeholder titles and recruiting forms without a role.
	`^(?:jobs?|job title|job openings|open (?:positions?|roles?)|other positions|(?:job |career |open )?opportunities|available positions|careers|job not found|apply now|apply here|join (?:us|(?:our|the) team))$` +
		`|^(?:test ?[0-9]*|(?:test|dummy|sample|demo) (?:job|role|position|posting|requisition) ?[0-9]*|api generated job|anything|anything else|everything else|your dream job|other opportunities|open call|job alerts?|all positions|job application)$` +
		`|^(?:一般募集|open (?:enquiry|inquiry)|generic application|speculative|proactive applications?|i m up for anything|we (?:are|re) always looking for talented people|early talent program|submit an application|application form|our vacancies|all jobs|job search|job seeker faq)$` +
		`|^(?:talent|general talents|connect with our team|internship opportunities|work (?:with|for) us|general (?:job openings?|opportunit(?:y|ies)))$` +
		`|^(?:kickstart your career at [a-z0-9]+|no fit yet reach out anyway|get in touch|other|other roles|general|build your role|we (?:re|are) hiring|join our (?:community|bench)|connect with tapestry|your next role with revivn)$` +
		`|^(?:(?:your )?dream job(?: [a-z]+ department)?|interested in (?:working with us|joining our team|applying|an internship(?: with us share your info here)?)|looking for another (?:scientific|business operational) role)$` +
		`|^(?:(?:your )?dream job(?: [a-z]+){1,2}|connect with us at [a-z]+ 20[0-9]{2}|join our tech community as (?:freelancer|working student) m f d)$` +
		// Invitations to leave a CV. Require a word boundary after a prefix.
		`|^(?:(?:still )?don ?t see|didn ?t (?:see|find)|haven ?t found (?:a|the|your) (?:[a-z]+ )?(?:role|job|position)|not seeing|can ?t find|no (?:matching|current|suitable|open) (?:roles?|positions?|jobs?|openings?)|no vacancies|stay connected|(?:express|submit) your interest|we (?:still )?want to hear from you)(?: |$)` +
		`|^(?:drop (?:a |your )?(?:resume|cv)|introduce yourself|speculative cv|send (?:us )?your (?:resume|cv)|join (?:our |the )?talent)(?: |$)` +
		// Talent pools may contain a department or a specific-looking title.
		`|(?:^| )(?:talent pooling|always pooling (?:and )?hiring|express your interest)$` +
		`|^express interest in future(?: |$)` +
		`|^(?:join our network|open positions for emerging talent|(?:initiative|prospective|unsolicited) job applications?|neurips 20[0-9]{2} job application)$` +
		`|(?:^| )(?:talent (?:pools?|network|community|communities|pipeline|database|bank)|(?:general|open|spontaneous|speculative|unsolicited|voluntary) applications?|general interest|expressions? of interest)(?: |$)` +
		`|(?:^| )(?:future (?:roles?|consideration|prospects|(?:[a-z]+ )?openings?|(?:open )?positions?|(?:(?:contract|job|employment|internship|career) )?opportunit(?:y|ies))|register your interest|submit (?:your )?(?:resume|cv))(?: |$)` +
		`|(?:^| )(?:general resume submission|general (?:submissions?|consideration|inquiries)|candidate (?:pools?|pipeline)|any (?:role|position)|do not apply)(?: |$)` +
		`|(?:^| )(?:resume (?:bank|drop|pool)|cv (?:bank|drop|pool)|interest (?:form|registration)|expressions? for interest|don ?t see your city apply here|apply here to get into our system|job opportunities for [a-z ]+ speaking talent)(?: |$)` +
		`|(?:^| )(?:general (?:job|freelance|internship|employment) applications?|general employment inquir(?:y|ies)|general opportunities at|general open call for applications?)(?: |$)` +
		`|(?:^| )(?:register (?:your (?:cv|resume)|in our candidate data ?base)|no job posted|don ?t see your (?:ideal|perfect) (?:role|job|position)|open job board$)(?: |$)` +
		`|^(?:ai trainers network|shape the future of ai [a-z ]+ talent hub)(?: |$)` +
		`|^(?:job posting template|open call for founders|(?:open )?resume submission|open roles (?:at|with) .+|roster of interns open call)$` +
		`|(?:^| )(?:pipeline requisition|internship pipeline|let s keep in touch|future (?:lpn|rn) let s connect)(?: |$)` +
		// Localized open applications on European and international boards.
		`|(?:^| )(?:candidatura aperta|candidature aperte|banque de candidatures?)(?: |$)` +
		`|^no (?:encontraste|encuentras|has encontrado|ves) (?:tu|la|una) (?:vacante|oferta|posicion)(?: |$)` +
		`|(?:^| )(?:autocandidaturas?|candidaturas? espontaneas?|candidatures? spontanees?|postulacion espontanea|bolsa de empleo|candidatura libre|candidat(?:ura|ure) spontanea|banco de (?:talentos?|curriculos))(?: |$)` +
		`|(?:^| )(?:(?:open|spontane) sollicitatie|talentpools?|bewerberpools?|(?:initiativ|spontan)bewerbung(?:en)?|bewerbung auf eigene initiative)(?: |$)` +
		`|(?:^| )(?:spontan(?:an)?sok(?:an|ningar)|intresseanmalan|oppen ansokan|apen s[øo]knad|avoin hakemus)(?: |$)` +
		`|^(?:[a-z0-9]+ )?virtual (?:job|careers?) fair(?: |$)` +
		// Do not exclude job fair coordinators and hiring event specialists.
		`|(?:^| )(?:hiring (?:event|day)(?: |$)|open day$)` +
		`|(?:^| )(?:(?:job|careers?|recruitment) fair|open house)(?:$| (?:[0-9]+|applicants?|x|at|in|on|jan(?:uary)?|feb(?:ruary)?|mar(?:ch)?|apr(?:il)?|may|jun(?:e)?|jul(?:y)?|aug(?:ust)?|sep(?:tember)?|oct(?:ober)?|nov(?:ember)?|dec(?:ember)?)(?: |$))`)

var directoryLink = regexp.MustCompile(`^https://[^/]+(?:/(?:careers|jobs|open-positions|jobs/search)?/?)?$`)

// Distinguish the job of running a fair or building applications from
// invitations to attend or apply. Check the rest of the title for pools.
var rolePhrase = regexp.MustCompile(`\b(?:(?:general|open) applications? (?:engineers?|developers?|architects?|specialists?|analysts?)|(?:(?:job|careers?) fair|hiring (?:events?|day)|open house) (?:coordinator|manager|producer|specialist|assistant|recruiter|organi[sz]er))\b`)

// Require a standalone recruiting label. Pipeline engineers, investment
// vehicles named Evergreen and lab work involving sample pooling are valid.
const recruitingMarker = `(?:evergreen|pipeline|future talent|(?:(?:for|active|candidate)\s+)?pooling(?:\s+only)?)`

var recruitingLabel = regexp.MustCompile(`(?i)(?:^careers@\S+$|\(\s*` + recruitingMarker + `\s*\)|\[\s*` + recruitingMarker + `\s*\]|['‘]evergreen['’])`)

// Only date explicitly time-bound programmes and school-year cohorts.
// Technical version numbers, conventional publication ages and class
// qualifications are not evidence that a posting has closed.
var recruitmentYear = regexp.MustCompile(`\b(?:talent program(?:me)?|teacher|internship(?: [a-z]+){0,8}|l ete) (20[0-9]{2})(?: ((?:20)?[0-9]{2}))?(?: jobs d ete)?$|\b(20[0-9]{2}) intake$`)

// TitleRules identifies the same predicate for a resumable cache review.
func TitleRules() string {
	return Hash(strings.Join([]string{nonVacancy.String(), rolePhrase.String(), recruitingLabel.String(), recruitmentYear.String(), strconv.Itoa(time.Now().UTC().Year())}, "\n"))
}

// VacancyTitle accepts a title already normalized by core.Fold.
func VacancyTitle(title string) bool {
	if title == "" {
		return false
	}
	if strings.Contains(title, "application") || strings.Contains(title, " fair ") || strings.Contains(title, "hiring ") || strings.Contains(title, "open house") {
		title = rolePhrase.ReplaceAllString(title, "role")
	}
	if strings.Contains(title, "20") {
		if match := recruitmentYear.FindStringSubmatch(title); match != nil {
			year, _ := strconv.Atoi(match[1] + match[3])
			if match[2] != "" {
				end, _ := strconv.Atoi(match[2])
				if len(match[2]) == 2 {
					end += 2000
				}
				year = max(year, end)
			}
			if year+1 < time.Now().UTC().Year() {
				return false
			}
		}
	}
	return !nonVacancy.MatchString(title)
}

// PostedRole applies the same screening to incoming and cached listings.
// Only potential labels require the original, unfolded title.
func PostedRole(folded, original string) bool {
	return VacancyTitle(folded) && !recruitingLabel.MatchString(original)
}

func vacancy(ad Ad) bool {
	return PostedRole(core.Fold(ad.Job.Title), ad.Job.Title) && !directoryLink.MatchString(strings.ToLower(ad.Job.URL))
}
