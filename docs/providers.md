# Provider identifiers

Use **Filters → Choose specific boards** to look up a public posting URL. The examples below describe the identifiers each reader recognizes. Some adapters support only prevalidated sites, languages or countries. Check [the provider validation code](../internal/find/platform.go) and [board schema](../internal/core/types.go) for the exact provider names and handles accepted in a [catalog file](catalog.md#files).

A supported provider starts with no boards enrolled. An adapter can contact the employer, a hiring platform or an associated directory. Review their terms before activation.

| Board | Handle |
| --- | --- |
| Ashby, Greenhouse, Lever, Lever EU, Workable, SmartRecruiters, Gem | Public board slug. Ashby names can include spaces. |
| Technology employers | An employer handle from [the adapter list](../internal/find/technology.go), such as `apple` or `google`. Some readers are regional. |
| iCIMS Career Sites | A registered employer hostname such as `careers.amd.com`. An unavailable site remains pending or shows its last error. |
| Rippling, BambooHR, Pinpoint, JazzHR, Kula, Freshteam, Manatal, Deel, Recruiterflow, Trakstar Hire, Screenloop, JOIN, JobScore, Dover, InHire, Needle, Polymer, Keka, Lucca, PyjamaHR, Homerun, Omni HR, Humi | Company slug in the public hiring board URL. |
| HiringThing | Employer slug. Jobs recognizes `hiringthing.com`, `prismhr-hire.com`, `primepay-recruit.com` and `viewpointhr-ats.com` for the same tenant. The older `rippling-ats.com` sites have their own handles. |
| HiBob | Published career sites such as `xanadu` and `kiteworks`. The browser checks the employer, visible titles, posting count and selected role against the site’s own listings. |
| Feishu | Registered experienced and campus sites such as `minimax` and `minimax-campus`. The browser checks the job list against the links and titles on the employer’s page. |
| Moka | `employer.social.siteID` or `employer.campus.siteID`, e.g. `tesla.social.46129`. Each public page exposes a sample of current requisitions. Jobs labels the short summaries and keeps the original job link. |
| Talentio | Tenant and job index ID, such as `preferred.4618`. |
| Greeting | Registered hiring sites such as Upstage. |
| WeRecruit | Employer and language, such as `groupe-lindera.fr` or `naver-labs-europe.en`. |
| Zoho Recruit | The full careers URL, including its site name, for `.com`, `.eu` or `.in`. |
| Employment Hero | The employer’s `/jobs/organisations/…/` address. The region and employer together identify the board. |
| ADP Workforce Now | Recruitment page URL from a registered employer. Both company and career center must match the employer’s own site. |
| TriNet Hire | Company ID and slug from `/companies/34686-adela-inc/jobs/embed` or an individual posting |
| Paylocity | Employer UUID in the public `/Recruiting/Jobs/All/` address |
| Comeet | Company and site code such as `example.12.ABC` |
| EURES | `portal` for the central portal, `job-days` for European Job Days or `slovakia` for EURES Slovakia |
| Workday | Tenant, shard and site, e.g. `example.wd5.Careers`. Read directly from the public job search. |
| SAP SuccessFactors | A supported careers hostname. The reader accepts table and tile layouts and certain structured job pages. |
| Oracle Recruiting | Tenant, region and site such as `hdjq.fa.us2.CX_1`. Jobs verifies the site number before reading requisitions. |
| Recruitee, Breezy HR | Company subdomain on the provider's public careers site |
| Jobvite | Company handle from a public Jobvite board. Checks complete inventories behind featured lists and department previews. |
| Teamtailor | Public careers hostname with `/jobs.rss` |
| Phenom | Registered careers hostname with region and language, such as `careers.akzonobel.com.gb.en`. |
| Prospective | The numeric medium ID from the employer’s public board. |
| Employer careers | `jobs.bayer.com` with individual structured JobPosting records |
| Personio | Tenant, with `.de` for the German host |
| Factorial | Public careers host. `factorial.com` and the former `factorialhr.com` share a board. `factorial.es` stays separate. |
| Atom | Host with a `/jobs/feed.xml` feed |
| Structured careers | Host with a `/careers` index linking to on-site JobPosting records, or a public October board such as `starcloud.octbr.ai` |
