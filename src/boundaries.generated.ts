// Generated from Go by npm run generate.
export const boundarySchemas = {
  "CareerProposal": {
    "additionalProperties": false,
    "properties": {
      "cv": {
        "$ref": "#/components/schemas/CVSections"
      },
      "linkedin": {
        "$ref": "#/components/schemas/LinkedInProfile"
      },
      "review": {
        "$ref": "#/components/schemas/Feedback"
      }
    },
    "type": "object"
  },
  "CVSections": {
    "additionalProperties": false,
    "properties": {
      "additional": {
        "maxLength": 1800,
        "type": "string"
      },
      "education": {
        "items": {
          "$ref": "#/components/schemas/CareerEntry"
        },
        "maxItems": 10,
        "type": "array"
      },
      "experience": {
        "items": {
          "$ref": "#/components/schemas/CareerEntry"
        },
        "maxItems": 18,
        "type": "array"
      },
      "headline": {
        "maxLength": 180,
        "type": "string"
      },
      "projects": {
        "items": {
          "$ref": "#/components/schemas/CareerEntry"
        },
        "maxItems": 10,
        "type": "array"
      },
      "skills": {
        "maxLength": 1000,
        "type": "string"
      },
      "summary": {
        "maxLength": 1800,
        "type": "string"
      }
    },
    "required": [
      "headline",
      "summary",
      "skills",
      "experience",
      "education",
      "projects",
      "additional"
    ],
    "type": "object"
  },
  "CareerEntry": {
    "additionalProperties": false,
    "properties": {
      "dates": {
        "maxLength": 80,
        "type": "string"
      },
      "details": {
        "maxLength": 2400,
        "type": "string"
      },
      "location": {
        "maxLength": 120,
        "type": "string"
      },
      "organization": {
        "maxLength": 180,
        "type": "string"
      },
      "title": {
        "maxLength": 180,
        "type": "string"
      }
    },
    "required": [
      "title",
      "organization",
      "location",
      "dates",
      "details"
    ],
    "type": "object"
  },
  "LinkedInProfile": {
    "additionalProperties": false,
    "properties": {
      "about": {
        "maxLength": 2600,
        "type": "string"
      },
      "additional": {
        "maxLength": 1800,
        "type": "string"
      },
      "education": {
        "maxLength": 3000,
        "type": "string"
      },
      "experience": {
        "maxLength": 8000,
        "type": "string"
      },
      "featured": {
        "maxLength": 2000,
        "type": "string"
      },
      "headline": {
        "maxLength": 220,
        "type": "string"
      },
      "skills": {
        "maxLength": 1000,
        "type": "string"
      }
    },
    "required": [
      "headline",
      "about",
      "experience",
      "education",
      "skills",
      "featured",
      "additional"
    ],
    "type": "object"
  },
  "Feedback": {
    "additionalProperties": false,
    "properties": {
      "next": {
        "maxLength": 600,
        "minLength": 1,
        "type": "string"
      },
      "points": {
        "items": {
          "$ref": "#/components/schemas/Advice"
        },
        "maxItems": 5,
        "minItems": 1,
        "type": "array"
      },
      "summary": {
        "maxLength": 900,
        "minLength": 1,
        "type": "string"
      }
    },
    "required": [
      "summary",
      "points",
      "next"
    ],
    "type": "object"
  },
  "Advice": {
    "additionalProperties": false,
    "properties": {
      "action": {
        "maxLength": 1000,
        "minLength": 1,
        "type": "string"
      },
      "finding": {
        "maxLength": 800,
        "minLength": 1,
        "type": "string"
      },
      "topic": {
        "maxLength": 120,
        "minLength": 1,
        "type": "string"
      }
    },
    "required": [
      "topic",
      "finding",
      "action"
    ],
    "type": "object"
  },
  "CareerState": {
    "additionalProperties": false,
    "properties": {
      "draft": {
        "$ref": "#/components/schemas/CareerDraft"
      },
      "history": {
        "items": {
          "$ref": "#/components/schemas/Edition"
        },
        "type": "array"
      },
      "profileRev": {
        "format": "int32",
        "type": "integer"
      },
      "rev": {
        "format": "int32",
        "type": "integer"
      }
    },
    "required": [
      "rev",
      "profileRev",
      "draft",
      "history"
    ],
    "type": "object"
  },
  "CareerDraft": {
    "additionalProperties": false,
    "properties": {
      "cv": {
        "$ref": "#/components/schemas/CVSections"
      },
      "email": {
        "maxLength": 200,
        "type": "string"
      },
      "linkedin": {
        "$ref": "#/components/schemas/LinkedInProfile"
      },
      "links": {
        "maxLength": 500,
        "type": "string"
      },
      "location": {
        "maxLength": 120,
        "type": "string"
      },
      "name": {
        "maxLength": 90,
        "minLength": 1,
        "type": "string"
      },
      "phone": {
        "maxLength": 45,
        "type": "string"
      },
      "style": {
        "enum": [
          "modern",
          "classic"
        ],
        "type": "string"
      },
      "target": {
        "maxLength": 6000,
        "type": "string"
      },
      "title": {
        "maxLength": 100,
        "minLength": 1,
        "type": "string"
      }
    },
    "required": [
      "title",
      "target",
      "style",
      "name",
      "email",
      "phone",
      "location",
      "links",
      "cv",
      "linkedin"
    ],
    "type": "object"
  },
  "Edition": {
    "additionalProperties": false,
    "properties": {
      "created": {
        "type": "string"
      },
      "rev": {
        "format": "int32",
        "type": "integer"
      },
      "title": {
        "type": "string"
      }
    },
    "required": [
      "rev",
      "title",
      "created"
    ],
    "type": "object"
  },
  "Catalog": {
    "additionalProperties": false,
    "properties": {
      "boards": {
        "items": {
          "$ref": "#/components/schemas/CatalogBoard"
        },
        "type": "array"
      },
      "discoveryEnabled": {
        "type": "boolean"
      },
      "enabled": {
        "type": "boolean"
      },
      "lastAdded": {
        "format": "int32",
        "type": "integer"
      },
      "lastDiscovery": {
        "type": "string"
      },
      "lastHits": {
        "format": "int32",
        "type": "integer"
      },
      "lastReport": {
        "type": "string"
      },
      "platsbankenChecked": {
        "type": "string"
      },
      "platsbankenEnabled": {
        "type": "boolean"
      },
      "platsbankenFailed": {
        "type": "boolean"
      },
      "providers": {
        "items": {
          "$ref": "#/components/schemas/ProviderStats"
        },
        "type": "array"
      },
      "total": {
        "format": "int64",
        "type": "integer"
      }
    },
    "required": [
      "discoveryEnabled",
      "platsbankenEnabled",
      "enabled",
      "providers",
      "boards",
      "total",
      "lastDiscovery",
      "lastHits",
      "lastAdded",
      "lastReport",
      "platsbankenChecked",
      "platsbankenFailed"
    ],
    "type": "object"
  },
  "CatalogBoard": {
    "additionalProperties": false,
    "properties": {
      "added": {
        "format": "int32",
        "type": "integer"
      },
      "board": {
        "$ref": "#/components/schemas/Board"
      },
      "cached": {
        "format": "int32",
        "type": "integer"
      },
      "checked": {
        "type": "string"
      },
      "complete": {
        "type": "boolean"
      },
      "continuing": {
        "type": "boolean"
      },
      "discovered": {
        "type": "string"
      },
      "due": {
        "type": "string"
      },
      "firstCheck": {
        "$ref": "#/components/schemas/FirstCheck"
      },
      "inspected": {
        "format": "int32",
        "minimum": 0,
        "type": "integer"
      },
      "inventory": {
        "format": "int32",
        "minimum": 0,
        "type": "integer"
      },
      "name": {
        "type": "string"
      },
      "observed": {
        "format": "int32",
        "type": "integer"
      },
      "origin": {
        "enum": [
          "directory",
          "discovery",
          "selected"
        ],
        "type": "string"
      },
      "platsbanken": {
        "type": "string"
      },
      "reading": {
        "type": "boolean"
      },
      "report": {
        "type": "string"
      },
      "retry": {
        "$ref": "#/components/schemas/BoardRetry"
      },
      "retryAfter": {
        "type": "string"
      },
      "retryQueued": {
        "type": "boolean"
      },
      "url": {
        "type": "string"
      },
      "verified": {
        "type": "string"
      }
    },
    "required": [
      "board",
      "name",
      "url",
      "origin",
      "discovered",
      "platsbanken",
      "verified",
      "checked",
      "due",
      "observed",
      "cached",
      "added",
      "complete",
      "continuing",
      "report"
    ],
    "type": "object"
  },
  "Board": {
    "additionalProperties": false,
    "properties": {
      "name": {
        "maxLength": 120,
        "type": "string"
      },
      "provider": {
        "enum": [
          "greenhouse",
          "lever",
          "lever-eu",
          "ashby",
          "workable",
          "smartrecruiters",
          "gem",
          "workday",
          "successfactors",
          "oracle",
          "prospective",
          "recruitee",
          "breezy",
          "jobvite",
          "eures",
          "tech",
          "yc",
          "rippling",
          "bamboohr",
          "comeet",
          "pinpoint",
          "jazzhr",
          "kula",
          "freshteam",
          "manatal",
          "deel",
          "recruiterflow",
          "paylocity",
          "trakstar",
          "screenloop",
          "join",
          "jobscore",
          "dover",
          "lucca",
          "pyjama",
          "omnihr",
          "moka",
          "talentio",
          "greeting",
          "werecruit",
          "homerun",
          "humi",
          "feishu",
          "hibob",
          "icims",
          "employmenthero",
          "keka",
          "zoho",
          "polymer",
          "trinethire",
          "adp",
          "inhire",
          "needle",
          "hiringthing",
          "ripplingats",
          "employer",
          "teamtailor",
          "phenom",
          "personio",
          "factorial",
          "atom",
          "careers"
        ],
        "type": "string"
      },
      "slug": {
        "pattern": "^[a-zA-Z0-9][a-zA-Z0-9_. -]{0,119}$",
        "type": "string"
      }
    },
    "required": [
      "provider",
      "slug"
    ],
    "type": "object"
  },
  "FirstCheck": {
    "additionalProperties": false,
    "properties": {
      "source": {
        "maxLength": 145,
        "minLength": 3,
        "type": "string"
      }
    },
    "required": [
      "source"
    ],
    "type": "object"
  },
  "BoardRetry": {
    "additionalProperties": false,
    "properties": {
      "checked": {
        "maxLength": 35,
        "minLength": 20,
        "type": "string"
      },
      "source": {
        "maxLength": 145,
        "minLength": 3,
        "type": "string"
      }
    },
    "required": [
      "source",
      "checked"
    ],
    "type": "object"
  },
  "ProviderStats": {
    "additionalProperties": false,
    "properties": {
      "discovered": {
        "format": "int32",
        "type": "integer"
      },
      "failing": {
        "format": "int32",
        "type": "integer"
      },
      "pending": {
        "format": "int32",
        "type": "integer"
      },
      "provider": {
        "type": "string"
      },
      "total": {
        "format": "int32",
        "type": "integer"
      },
      "verified": {
        "format": "int32",
        "type": "integer"
      }
    },
    "required": [
      "provider",
      "total",
      "verified",
      "discovered",
      "pending",
      "failing"
    ],
    "type": "object"
  },
  "Details": {
    "additionalProperties": false,
    "properties": {
      "change": {
        "$ref": "#/components/schemas/Change"
      },
      "closed": {
        "type": "boolean"
      },
      "descriptionCheck": {
        "$ref": "#/components/schemas/DescriptionCheck"
      },
      "history": {
        "items": {
          "$ref": "#/components/schemas/Event"
        },
        "type": "array"
      },
      "job": {
        "$ref": "#/components/schemas/Listing"
      },
      "payDisclosures": {
        "items": {
          "$ref": "#/components/schemas/PayDisclosure"
        },
        "maxItems": 12,
        "type": "array"
      },
      "payExcerpts": {
        "items": {
          "type": "string"
        },
        "maxItems": 3,
        "type": "array"
      },
      "related": {
        "items": {
          "$ref": "#/components/schemas/RelatedOffer"
        },
        "maxItems": 3,
        "type": "array"
      },
      "rev": {
        "format": "int32",
        "type": "integer"
      },
      "salaryQuotes": {
        "items": {
          "$ref": "#/components/schemas/SalaryQuote"
        },
        "maxItems": 12,
        "type": "array"
      },
      "source": {
        "type": "string"
      },
      "sources": {
        "items": {
          "$ref": "#/components/schemas/Source"
        },
        "type": "array"
      },
      "stale": {
        "type": "boolean"
      },
      "unlisted": {
        "type": "boolean"
      }
    },
    "required": [
      "job",
      "rev",
      "source",
      "closed",
      "unlisted",
      "sources",
      "stale",
      "history"
    ],
    "type": "object"
  },
  "Change": {
    "additionalProperties": false,
    "properties": {
      "applicationRev": {
        "format": "int32",
        "minimum": 0,
        "type": "integer"
      },
      "approve": {
        "type": "boolean"
      },
      "followUp": {
        "maxLength": 10,
        "type": "string"
      },
      "id": {
        "maxLength": 64,
        "minLength": 64,
        "type": "string"
      },
      "nextAction": {
        "maxLength": 180,
        "type": "string"
      },
      "notes": {
        "maxLength": 8000,
        "type": "string"
      },
      "packet": {
        "$ref": "#/components/schemas/Packet"
      },
      "profile": {
        "maxLength": 36,
        "minLength": 1,
        "type": "string"
      },
      "profileRev": {
        "format": "int32",
        "minimum": 1,
        "type": "integer"
      },
      "rev": {
        "format": "int32",
        "minimum": 1,
        "type": "integer"
      },
      "stage": {
        "enum": [
          "saved",
          "preparing",
          "applied",
          "interview",
          "offer",
          "rejected",
          "withdrawn",
          "dismissed"
        ],
        "type": "string"
      }
    },
    "required": [
      "profile",
      "profileRev",
      "id",
      "rev",
      "applicationRev",
      "stage",
      "notes",
      "followUp",
      "nextAction",
      "packet",
      "approve"
    ],
    "type": "object"
  },
  "Packet": {
    "additionalProperties": false,
    "properties": {
      "answers": {
        "items": {
          "$ref": "#/components/schemas/Answer"
        },
        "maxItems": 80,
        "type": "array"
      },
      "document": {
        "maxLength": 36,
        "type": "string"
      },
      "letter": {
        "maxLength": 9000,
        "type": "string"
      }
    },
    "required": [
      "letter",
      "answers",
      "document"
    ],
    "type": "object"
  },
  "Answer": {
    "additionalProperties": false,
    "properties": {
      "evidence": {
        "maxLength": 500,
        "type": "string"
      },
      "question": {
        "maxLength": 600,
        "minLength": 1,
        "type": "string"
      },
      "required": {
        "type": "boolean"
      },
      "value": {
        "maxLength": 4000,
        "type": "string"
      }
    },
    "required": [
      "question",
      "value",
      "evidence",
      "required"
    ],
    "type": "object"
  },
  "DescriptionCheck": {
    "additionalProperties": false,
    "properties": {
      "earliest": {
        "type": "string"
      },
      "failed": {
        "type": "boolean"
      },
      "queued": {
        "type": "boolean"
      },
      "requested": {
        "type": "boolean"
      }
    },
    "required": [
      "queued",
      "requested",
      "failed"
    ],
    "type": "object"
  },
  "Event": {
    "additionalProperties": false,
    "properties": {
      "detail": {
        "type": "string"
      },
      "name": {
        "type": "string"
      },
      "when": {
        "type": "string"
      }
    },
    "required": [
      "name",
      "detail",
      "when"
    ],
    "type": "object"
  },
  "Listing": {
    "additionalProperties": false,
    "properties": {
      "areas": {
        "maxLength": 2500,
        "type": "string"
      },
      "bands": {
        "items": {
          "$ref": "#/components/schemas/SalaryBand"
        },
        "maxItems": 30,
        "type": "array"
      },
      "company": {
        "maxLength": 180,
        "type": "string"
      },
      "contract": {
        "enum": [
          "unknown",
          "full-time",
          "part-time",
          "contract",
          "internship",
          "temporary"
        ],
        "type": "string"
      },
      "description": {
        "maxLength": 24000,
        "type": "string"
      },
      "expires": {
        "maxLength": 10,
        "type": "string"
      },
      "location": {
        "maxLength": 300,
        "type": "string"
      },
      "pay": {
        "$ref": "#/components/schemas/Pay"
      },
      "published": {
        "maxLength": 40,
        "type": "string"
      },
      "title": {
        "maxLength": 300,
        "minLength": 1,
        "type": "string"
      },
      "url": {
        "maxLength": 2048,
        "minLength": 8,
        "type": "string"
      },
      "work": {
        "enum": [
          "unknown",
          "remote",
          "hybrid",
          "onsite"
        ],
        "type": "string"
      }
    },
    "required": [
      "title",
      "company",
      "location",
      "url",
      "description",
      "work",
      "contract",
      "pay",
      "published"
    ],
    "type": "object"
  },
  "SalaryBand": {
    "additionalProperties": false,
    "properties": {
      "label": {
        "maxLength": 150,
        "type": "string"
      },
      "pay": {
        "$ref": "#/components/schemas/Pay"
      }
    },
    "required": [
      "label",
      "pay"
    ],
    "type": "object"
  },
  "Pay": {
    "additionalProperties": false,
    "properties": {
      "currency": {
        "maxLength": 3,
        "type": "string"
      },
      "high": {
        "format": "int64",
        "maximum": 1000000000,
        "minimum": 0,
        "type": "integer"
      },
      "low": {
        "format": "int64",
        "maximum": 1000000000,
        "minimum": 0,
        "type": "integer"
      },
      "period": {
        "enum": [
          "unknown",
          "year",
          "month",
          "hour",
          "day",
          "week"
        ],
        "type": "string"
      },
      "symbol": {
        "enum": [
          "$"
        ],
        "type": "string"
      }
    },
    "required": [
      "low",
      "high",
      "currency",
      "period"
    ],
    "type": "object"
  },
  "PayDisclosure": {
    "additionalProperties": false,
    "properties": {
      "kind": {
        "enum": [
          "target",
          "total",
          "compensation",
          "regional",
          "base"
        ],
        "type": "string"
      },
      "pay": {
        "$ref": "#/components/schemas/Pay"
      },
      "text": {
        "maxLength": 400,
        "type": "string"
      }
    },
    "required": [
      "kind",
      "pay",
      "text"
    ],
    "type": "object"
  },
  "RelatedOffer": {
    "additionalProperties": false,
    "properties": {
      "company": {
        "type": "string"
      },
      "id": {
        "maxLength": 64,
        "minLength": 64,
        "type": "string"
      },
      "source": {
        "type": "string"
      },
      "stage": {
        "enum": [
          "",
          "saved",
          "preparing",
          "applied",
          "interview",
          "offer",
          "rejected",
          "withdrawn"
        ],
        "type": "string"
      },
      "title": {
        "type": "string"
      }
    },
    "required": [
      "id",
      "title",
      "company",
      "stage"
    ],
    "type": "object"
  },
  "SalaryQuote": {
    "additionalProperties": false,
    "properties": {
      "pay": {
        "$ref": "#/components/schemas/Pay"
      },
      "region": {
        "maxLength": 70,
        "type": "string"
      },
      "text": {
        "maxLength": 400,
        "type": "string"
      }
    },
    "required": [
      "pay",
      "text"
    ],
    "type": "object"
  },
  "Source": {
    "additionalProperties": false,
    "properties": {
      "source": {
        "type": "string"
      },
      "url": {
        "type": "string"
      }
    },
    "required": [
      "source",
      "url"
    ],
    "type": "object"
  },
  "Directory": {
    "additionalProperties": false,
    "properties": {
      "employers": {
        "items": {
          "$ref": "#/components/schemas/Employer"
        },
        "type": "array"
      },
      "size": {
        "format": "int64",
        "type": "integer"
      }
    },
    "required": [
      "employers",
      "size"
    ],
    "type": "object"
  },
  "Employer": {
    "additionalProperties": false,
    "properties": {
      "board": {
        "$ref": "#/components/schemas/Board"
      },
      "name": {
        "type": "string"
      }
    },
    "required": [
      "name",
      "board"
    ],
    "type": "object"
  },
  "InterviewAdvice": {
    "additionalProperties": false,
    "properties": {
      "feedback": {
        "$ref": "#/components/schemas/Feedback"
      },
      "probe": {
        "$ref": "#/components/schemas/Probe"
      }
    },
    "type": "object"
  },
  "Probe": {
    "additionalProperties": false,
    "properties": {
      "question": {
        "maxLength": 600,
        "minLength": 1,
        "type": "string"
      }
    },
    "required": [
      "question"
    ],
    "type": "object"
  },
  "LessonState": {
    "additionalProperties": false,
    "properties": {
      "attempts": {
        "format": "int32",
        "type": "integer"
      },
      "draft": {
        "$ref": "#/components/schemas/TrainingWork"
      },
      "due": {
        "type": "string"
      },
      "easyDue": {
        "type": "string"
      },
      "goodDue": {
        "type": "string"
      },
      "history": {
        "items": {
          "$ref": "#/components/schemas/Attempt"
        },
        "type": "array"
      },
      "language": {
        "enum": [
          "python",
          "javascript"
        ],
        "type": "string"
      },
      "leetcodeLog": {
        "$ref": "#/components/schemas/LeetCodeRecord"
      },
      "lesson": {
        "$ref": "#/components/schemas/Lesson"
      },
      "rev": {
        "format": "int32",
        "type": "integer"
      }
    },
    "required": [
      "lesson",
      "language",
      "rev",
      "attempts",
      "history",
      "due",
      "goodDue",
      "easyDue"
    ],
    "type": "object"
  },
  "TrainingWork": {
    "additionalProperties": false,
    "properties": {
      "answer": {
        "format": "int32",
        "maximum": 2,
        "minimum": -1,
        "type": "integer"
      },
      "coached": {
        "description": "Received an AI hint or requested review before passing.",
        "type": "boolean"
      },
      "code": {
        "maxLength": 16000,
        "type": "string"
      },
      "hints": {
        "format": "int32",
        "maximum": 3,
        "minimum": 0,
        "type": "integer"
      },
      "interview": {
        "$ref": "#/components/schemas/InterviewWork"
      },
      "language": {
        "enum": [
          "python",
          "javascript"
        ],
        "type": "string"
      },
      "missed": {
        "description": "Missed the checkpoint or interview estimate on the first try.",
        "type": "boolean"
      },
      "notes": {
        "maxLength": 4000,
        "type": "string"
      },
      "passed": {
        "format": "int32",
        "maximum": 20,
        "minimum": -1,
        "type": "integer"
      },
      "solution": {
        "type": "boolean"
      }
    },
    "required": [
      "language",
      "code",
      "notes",
      "hints",
      "coached",
      "missed",
      "solution",
      "answer",
      "passed"
    ],
    "type": "object"
  },
  "InterviewWork": {
    "additionalProperties": false,
    "properties": {
      "calculated": {
        "description": "The learner checked the current estimate.",
        "type": "boolean"
      },
      "mode": {
        "enum": [
          "guided",
          "mock"
        ],
        "type": "string"
      },
      "response": {
        "$ref": "#/components/schemas/InterviewResponse"
      },
      "rubric": {
        "description": "In prompt order, -1 unrated, 0 missed, 1 covered.",
        "items": {
          "format": "int32",
          "type": "integer"
        },
        "maxItems": 4,
        "minItems": 4,
        "type": "array"
      },
      "seconds": {
        "description": "Time left on the optional practice timer.",
        "format": "int32",
        "maximum": 7200,
        "minimum": 0,
        "type": "integer"
      },
      "step": {
        "enum": [
          "learn",
          "scope",
          "build",
          "adapt",
          "review"
        ],
        "type": "string"
      }
    },
    "required": [
      "mode",
      "step",
      "response",
      "calculated",
      "rubric",
      "seconds"
    ],
    "type": "object"
  },
  "InterviewResponse": {
    "additionalProperties": false,
    "properties": {
      "approach": {
        "maxLength": 8000,
        "type": "string"
      },
      "estimate": {
        "maxLength": 24,
        "type": "string"
      },
      "flow": {
        "items": {
          "$ref": "#/components/schemas/FlowLink"
        },
        "maxItems": 12,
        "type": "array"
      },
      "followUp": {
        "maxLength": 3000,
        "type": "string"
      },
      "probe": {
        "maxLength": 600,
        "type": "string"
      },
      "reply": {
        "maxLength": 2400,
        "type": "string"
      },
      "scope": {
        "maxLength": 2400,
        "type": "string"
      },
      "validation": {
        "maxLength": 3000,
        "type": "string"
      }
    },
    "required": [
      "scope",
      "estimate",
      "approach",
      "validation",
      "followUp",
      "flow",
      "probe",
      "reply"
    ],
    "type": "object"
  },
  "FlowLink": {
    "additionalProperties": false,
    "properties": {
      "action": {
        "maxLength": 100,
        "type": "string"
      },
      "from": {
        "maxLength": 48,
        "type": "string"
      },
      "to": {
        "maxLength": 48,
        "type": "string"
      }
    },
    "required": [
      "from",
      "to",
      "action"
    ],
    "type": "object"
  },
  "Attempt": {
    "additionalProperties": false,
    "properties": {
      "challenge": {
        "type": "string"
      },
      "estimateUnit": {
        "type": "string"
      },
      "followUp": {
        "type": "string"
      },
      "rating": {
        "enum": [
          "again",
          "hard",
          "good",
          "easy"
        ],
        "type": "string"
      },
      "recorded": {
        "type": "string"
      },
      "work": {
        "$ref": "#/components/schemas/TrainingWork"
      }
    },
    "required": [
      "rating",
      "recorded",
      "work"
    ],
    "type": "object"
  },
  "LeetCodeRecord": {
    "additionalProperties": false,
    "properties": {
      "rev": {
        "format": "int32",
        "type": "integer"
      },
      "updated": {
        "type": "string"
      },
      "work": {
        "$ref": "#/components/schemas/LeetCodeWork"
      }
    },
    "required": [
      "rev",
      "updated",
      "work"
    ],
    "type": "object"
  },
  "LeetCodeWork": {
    "additionalProperties": false,
    "properties": {
      "brief": {
        "maxLength": 1800,
        "type": "string"
      },
      "code": {
        "maxLength": 16000,
        "type": "string"
      },
      "language": {
        "enum": [
          "python",
          "javascript",
          "typescript",
          "java",
          "cpp",
          "go",
          "rust",
          "csharp"
        ],
        "type": "string"
      },
      "notes": {
        "maxLength": 4000,
        "type": "string"
      },
      "status": {
        "enum": [
          "working",
          "revisit",
          "solved"
        ],
        "type": "string"
      }
    },
    "required": [
      "status",
      "language",
      "brief",
      "code",
      "notes"
    ],
    "type": "object"
  },
  "Lesson": {
    "additionalProperties": false,
    "properties": {
      "check": {
        "$ref": "#/components/schemas/Check"
      },
      "concept": {
        "type": "string"
      },
      "cost": {
        "type": "string"
      },
      "explanation": {
        "type": "string"
      },
      "extension": {
        "type": "string"
      },
      "hints": {
        "items": {
          "type": "string"
        },
        "type": "array"
      },
      "id": {
        "type": "string"
      },
      "interview": {
        "$ref": "#/components/schemas/Interview"
      },
      "javascript": {
        "type": "string"
      },
      "leetcode": {
        "type": "string"
      },
      "level": {
        "enum": [
          "beginner",
          "intermediate",
          "advanced"
        ],
        "type": "string"
      },
      "minutes": {
        "format": "int64",
        "type": "integer"
      },
      "parameters": {
        "type": "string"
      },
      "pitfall": {
        "type": "string"
      },
      "problem": {
        "type": "string"
      },
      "python": {
        "type": "string"
      },
      "tests": {
        "items": {
          "$ref": "#/components/schemas/Case"
        },
        "type": "array"
      },
      "title": {
        "type": "string"
      },
      "topic": {
        "type": "string"
      },
      "trace": {
        "$ref": "#/components/schemas/Trace"
      },
      "walkthrough": {
        "items": {
          "type": "string"
        },
        "type": "array"
      }
    },
    "required": [
      "concept",
      "walkthrough",
      "trace",
      "pitfall",
      "check",
      "problem",
      "parameters",
      "tests",
      "hints",
      "explanation",
      "python",
      "javascript",
      "cost",
      "extension",
      "leetcode",
      "id",
      "level",
      "title",
      "topic",
      "minutes"
    ],
    "type": "object"
  },
  "Check": {
    "additionalProperties": false,
    "properties": {
      "correct": {
        "format": "int32",
        "type": "integer"
      },
      "options": {
        "items": {
          "type": "string"
        },
        "type": "array"
      },
      "question": {
        "type": "string"
      },
      "why": {
        "type": "string"
      }
    },
    "required": [
      "question",
      "options",
      "correct",
      "why"
    ],
    "type": "object"
  },
  "Interview": {
    "additionalProperties": false,
    "properties": {
      "context": {
        "type": "string"
      },
      "estimate": {
        "$ref": "#/components/schemas/Estimate"
      },
      "flow": {
        "items": {
          "$ref": "#/components/schemas/FlowLink"
        },
        "type": "array"
      },
      "followUp": {
        "$ref": "#/components/schemas/FollowUp"
      },
      "implementation": {
        "type": "string"
      },
      "reading": {
        "$ref": "#/components/schemas/Reading"
      },
      "repair": {
        "$ref": "#/components/schemas/Repair"
      },
      "rubric": {
        "items": {
          "type": "string"
        },
        "type": "array"
      },
      "track": {
        "enum": [
          "system-design",
          "ai"
        ],
        "type": "string"
      }
    },
    "required": [
      "track",
      "context",
      "estimate",
      "followUp",
      "rubric",
      "flow",
      "implementation",
      "reading"
    ],
    "type": "object"
  },
  "Estimate": {
    "additionalProperties": false,
    "properties": {
      "question": {
        "type": "string"
      },
      "unit": {
        "type": "string"
      },
      "value": {
        "format": "int64",
        "type": "integer"
      },
      "why": {
        "type": "string"
      }
    },
    "required": [
      "question",
      "unit",
      "value",
      "why"
    ],
    "type": "object"
  },
  "FollowUp": {
    "additionalProperties": false,
    "properties": {
      "answer": {
        "type": "string"
      },
      "question": {
        "type": "string"
      }
    },
    "required": [
      "question",
      "answer"
    ],
    "type": "object"
  },
  "Reading": {
    "additionalProperties": false,
    "properties": {
      "title": {
        "type": "string"
      },
      "url": {
        "type": "string"
      }
    },
    "required": [
      "title",
      "url"
    ],
    "type": "object"
  },
  "Repair": {
    "additionalProperties": false,
    "properties": {
      "javascript": {
        "type": "string"
      },
      "python": {
        "type": "string"
      }
    },
    "required": [
      "python",
      "javascript"
    ],
    "type": "object"
  },
  "Case": {
    "additionalProperties": false,
    "properties": {
      "arguments": {
        "type": "string"
      },
      "expected": {
        "type": "string"
      },
      "focus": {
        "type": "string"
      }
    },
    "required": [
      "arguments",
      "expected",
      "focus"
    ],
    "type": "object"
  },
  "Trace": {
    "additionalProperties": false,
    "properties": {
      "columns": {
        "items": {
          "type": "string"
        },
        "type": "array"
      },
      "rows": {
        "items": {
          "items": {
            "type": "string"
          },
          "type": "array"
        },
        "type": "array"
      }
    },
    "required": [
      "columns",
      "rows"
    ],
    "type": "object"
  },
  "Portfolios": {
    "additionalProperties": false,
    "properties": {
      "companies": {
        "items": {
          "$ref": "#/components/schemas/PortfolioCompany"
        },
        "type": "array"
      },
      "fund": {
        "type": "string"
      },
      "hiring": {
        "format": "int32",
        "type": "integer"
      },
      "networks": {
        "items": {
          "$ref": "#/components/schemas/NetworkCounts"
        },
        "type": "array"
      },
      "openings": {
        "format": "int64",
        "type": "integer"
      },
      "total": {
        "format": "int64",
        "type": "integer"
      }
    },
    "required": [
      "fund",
      "hiring",
      "openings",
      "networks",
      "companies",
      "total"
    ],
    "type": "object"
  },
  "PortfolioCompany": {
    "additionalProperties": false,
    "properties": {
      "boards": {
        "items": {
          "$ref": "#/components/schemas/CompanyBoard"
        },
        "type": "array"
      },
      "checked": {
        "type": "string"
      },
      "domain": {
        "type": "string"
      },
      "funds": {
        "items": {
          "type": "string"
        },
        "type": "array"
      },
      "id": {
        "type": "string"
      },
      "name": {
        "type": "string"
      },
      "report": {
        "type": "string"
      },
      "website": {
        "pattern": "^https://",
        "type": "string"
      },
      "websiteDue": {
        "type": "string"
      }
    },
    "required": [
      "id",
      "name",
      "domain",
      "checked",
      "report",
      "funds",
      "boards"
    ],
    "type": "object"
  },
  "CompanyBoard": {
    "additionalProperties": false,
    "properties": {
      "board": {
        "$ref": "#/components/schemas/Board"
      },
      "cached": {
        "format": "int32",
        "type": "integer"
      },
      "checked": {
        "type": "string"
      },
      "complete": {
        "type": "boolean"
      },
      "continuing": {
        "type": "boolean"
      },
      "due": {
        "type": "string"
      },
      "employer": {
        "type": "string"
      },
      "firstCheck": {
        "$ref": "#/components/schemas/FirstCheck"
      },
      "inspected": {
        "format": "int32",
        "minimum": 0,
        "type": "integer"
      },
      "inventory": {
        "format": "int32",
        "minimum": 0,
        "type": "integer"
      },
      "reading": {
        "type": "boolean"
      },
      "report": {
        "type": "string"
      },
      "retry": {
        "$ref": "#/components/schemas/BoardRetry"
      },
      "retryAfter": {
        "type": "string"
      },
      "retryQueued": {
        "type": "boolean"
      },
      "source": {
        "type": "string"
      },
      "url": {
        "type": "string"
      },
      "verified": {
        "type": "string"
      }
    },
    "required": [
      "source",
      "employer",
      "board",
      "url",
      "checked",
      "verified",
      "complete",
      "continuing",
      "report",
      "due",
      "cached"
    ],
    "type": "object"
  },
  "NetworkCounts": {
    "additionalProperties": false,
    "properties": {
      "companies": {
        "format": "int32",
        "type": "integer"
      },
      "connected": {
        "format": "int32",
        "type": "integer"
      },
      "failing": {
        "format": "int32",
        "type": "integer"
      },
      "network": {
        "$ref": "#/components/schemas/Network"
      },
      "pending": {
        "format": "int32",
        "type": "integer"
      },
      "report": {
        "type": "string"
      },
      "unchecked": {
        "format": "int32",
        "type": "integer"
      },
      "updated": {
        "type": "string"
      },
      "verified": {
        "format": "int32",
        "type": "integer"
      }
    },
    "required": [
      "network",
      "companies",
      "connected",
      "verified",
      "pending",
      "failing",
      "updated",
      "unchecked",
      "report"
    ],
    "type": "object"
  },
  "Network": {
    "additionalProperties": false,
    "properties": {
      "directory": {
        "type": "string"
      },
      "id": {
        "type": "string"
      },
      "name": {
        "type": "string"
      }
    },
    "required": [
      "id",
      "name",
      "directory"
    ],
    "type": "object"
  },
  "Preview": {
    "additionalProperties": false,
    "properties": {
      "job": {
        "$ref": "#/components/schemas/Listing"
      },
      "structured": {
        "type": "boolean"
      }
    },
    "required": [
      "job",
      "structured"
    ],
    "type": "object"
  },
  "Problem": {
    "additionalProperties": false,
    "properties": {
      "detail": {
        "type": "string"
      }
    },
    "required": [
      "detail"
    ],
    "type": "object"
  },
  "QueuedCheck": {
    "additionalProperties": false,
    "properties": {
      "due": {
        "type": "string"
      }
    },
    "required": [
      "due"
    ],
    "type": "object"
  },
  "Receipt": {
    "additionalProperties": false,
    "properties": {
      "id": {
        "type": "string"
      },
      "rev": {
        "format": "int32",
        "type": "integer"
      },
      "run": {
        "type": "string"
      }
    },
    "required": [
      "id",
      "rev",
      "run"
    ],
    "type": "object"
  },
  "SearchUpdate": {
    "additionalProperties": false,
    "properties": {
      "boards": {
        "items": {
          "$ref": "#/components/schemas/BoardReport"
        },
        "type": "array"
      },
      "progress": {
        "$ref": "#/components/schemas/SearchProgress"
      }
    },
    "required": [
      "boards"
    ],
    "type": "object"
  },
  "BoardReport": {
    "additionalProperties": false,
    "properties": {
      "added": {
        "format": "int32",
        "type": "integer"
      },
      "board": {
        "$ref": "#/components/schemas/Board"
      },
      "checked": {
        "type": "string"
      },
      "complete": {
        "type": "boolean"
      },
      "continuing": {
        "type": "boolean"
      },
      "current": {
        "type": "boolean"
      },
      "firstCheck": {
        "$ref": "#/components/schemas/FirstCheck"
      },
      "inspected": {
        "format": "int32",
        "minimum": 0,
        "type": "integer"
      },
      "inventory": {
        "format": "int32",
        "minimum": 0,
        "type": "integer"
      },
      "latestCheck": {
        "type": "string"
      },
      "latestComplete": {
        "type": "boolean"
      },
      "latestReport": {
        "type": "string"
      },
      "name": {
        "type": "string"
      },
      "nextCheck": {
        "type": "string"
      },
      "observed": {
        "format": "int32",
        "type": "integer"
      },
      "reading": {
        "type": "boolean"
      },
      "report": {
        "type": "string"
      },
      "retry": {
        "$ref": "#/components/schemas/BoardRetry"
      },
      "retryAfter": {
        "type": "string"
      },
      "retryQueued": {
        "type": "boolean"
      },
      "url": {
        "type": "string"
      },
      "verified": {
        "type": "string"
      }
    },
    "required": [
      "board",
      "name",
      "url",
      "checked",
      "current",
      "complete",
      "observed",
      "added",
      "report"
    ],
    "type": "object"
  },
  "SearchProgress": {
    "additionalProperties": false,
    "properties": {
      "candidates": {
        "format": "int64",
        "minimum": 0,
        "type": "integer"
      },
      "comparing": {
        "format": "int64",
        "maximum": 8,
        "minimum": 0,
        "type": "integer"
      },
      "elapsed": {
        "format": "int64",
        "minimum": 0,
        "type": "integer"
      },
      "evaluated": {
        "format": "int64",
        "minimum": 0,
        "type": "integer"
      },
      "matched": {
        "format": "int64",
        "minimum": 0,
        "type": "integer"
      },
      "run": {
        "type": "string"
      },
      "scanned": {
        "format": "int64",
        "minimum": 0,
        "type": "integer"
      },
      "stage": {
        "enum": [
          "queued",
          "boards",
          "catalog",
          "ranking",
          "comparing",
          "publishing"
        ],
        "type": "string"
      }
    },
    "required": [
      "run",
      "stage",
      "elapsed",
      "scanned",
      "candidates",
      "evaluated",
      "matched",
      "comparing"
    ],
    "type": "object"
  },
  "TrainingPlan": {
    "additionalProperties": false,
    "properties": {
      "now": {
        "type": "string"
      },
      "tracks": {
        "items": {
          "$ref": "#/components/schemas/TrackProgress"
        },
        "type": "array"
      },
      "units": {
        "items": {
          "$ref": "#/components/schemas/UnitProgress"
        },
        "type": "array"
      }
    },
    "required": [
      "units",
      "tracks",
      "now"
    ],
    "type": "object"
  },
  "TrackProgress": {
    "additionalProperties": false,
    "properties": {
      "due": {
        "format": "int64",
        "type": "integer"
      },
      "practiced": {
        "format": "int64",
        "type": "integer"
      },
      "total": {
        "format": "int64",
        "type": "integer"
      },
      "track": {
        "enum": [
          "coding",
          "system-design",
          "ai"
        ],
        "type": "string"
      }
    },
    "required": [
      "track",
      "total",
      "practiced",
      "due"
    ],
    "type": "object"
  },
  "UnitProgress": {
    "additionalProperties": false,
    "properties": {
      "attempts": {
        "format": "int32",
        "type": "integer"
      },
      "debug": {
        "type": "boolean"
      },
      "due": {
        "type": "string"
      },
      "focus": {
        "items": {
          "type": "string"
        },
        "type": "array"
      },
      "handsOn": {
        "type": "boolean"
      },
      "id": {
        "type": "string"
      },
      "inProgress": {
        "type": "boolean"
      },
      "lastRubric": {
        "description": "Last rated interview's self-assessment in rubric order, independent of any newer draft.",
        "items": {
          "format": "int32",
          "type": "integer"
        },
        "maxItems": 4,
        "minItems": 4,
        "type": "array"
      },
      "leetcodeStatus": {
        "enum": [
          "working",
          "revisit",
          "solved"
        ],
        "type": "string"
      },
      "level": {
        "enum": [
          "beginner",
          "intermediate",
          "advanced"
        ],
        "type": "string"
      },
      "minutes": {
        "format": "int64",
        "type": "integer"
      },
      "pattern": {
        "$ref": "#/components/schemas/Check"
      },
      "streak": {
        "format": "int32",
        "type": "integer"
      },
      "title": {
        "type": "string"
      },
      "topic": {
        "type": "string"
      },
      "updated": {
        "type": "string"
      }
    },
    "required": [
      "pattern",
      "inProgress",
      "attempts",
      "streak",
      "due",
      "updated",
      "focus",
      "handsOn",
      "id",
      "level",
      "title",
      "topic",
      "minutes"
    ],
    "type": "object"
  },
  "Workspace": {
    "additionalProperties": false,
    "properties": {
      "boards": {
        "items": {
          "$ref": "#/components/schemas/BoardReport"
        },
        "type": "array"
      },
      "build": {
        "type": "string"
      },
      "counts": {
        "$ref": "#/components/schemas/Counts"
      },
      "coverage": {
        "items": {
          "$ref": "#/components/schemas/CatalogBoard"
        },
        "type": "array"
      },
      "documents": {
        "items": {
          "$ref": "#/components/schemas/File"
        },
        "type": "array"
      },
      "employer": {
        "type": "string"
      },
      "features": {
        "$ref": "#/components/schemas/Features"
      },
      "filterError": {
        "type": "string"
      },
      "jobs": {
        "items": {
          "$ref": "#/components/schemas/Card"
        },
        "type": "array"
      },
      "network": {
        "$ref": "#/components/schemas/Network"
      },
      "networks": {
        "items": {
          "$ref": "#/components/schemas/Network"
        },
        "type": "array"
      },
      "portalTopics": {
        "items": {
          "$ref": "#/components/schemas/PortalTopic"
        },
        "type": "array"
      },
      "profile": {
        "$ref": "#/components/schemas/ProfileInput"
      },
      "profiles": {
        "items": {
          "$ref": "#/components/schemas/ProfileSummary"
        },
        "type": "array"
      },
      "progress": {
        "$ref": "#/components/schemas/SearchProgress"
      },
      "searches": {
        "items": {
          "$ref": "#/components/schemas/SearchSummary"
        },
        "type": "array"
      },
      "stats": {
        "items": {
          "$ref": "#/components/schemas/Stats"
        },
        "type": "array"
      },
      "total": {
        "format": "int64",
        "type": "integer"
      }
    },
    "required": [
      "networks",
      "boards",
      "profiles",
      "documents",
      "searches",
      "jobs",
      "total",
      "counts",
      "features",
      "stats",
      "build"
    ],
    "type": "object"
  },
  "Counts": {
    "additionalProperties": false,
    "properties": {
      "due": {
        "format": "int64",
        "type": "integer"
      },
      "pipeline": {
        "format": "int64",
        "type": "integer"
      },
      "review": {
        "format": "int64",
        "type": "integer"
      },
      "shortlist": {
        "format": "int64",
        "type": "integer"
      }
    },
    "required": [
      "shortlist",
      "review",
      "pipeline",
      "due"
    ],
    "type": "object"
  },
  "File": {
    "additionalProperties": false,
    "properties": {
      "digest": {
        "type": "string"
      },
      "id": {
        "type": "string"
      },
      "name": {
        "type": "string"
      }
    },
    "required": [
      "id",
      "name",
      "digest"
    ],
    "type": "object"
  },
  "Features": {
    "additionalProperties": false,
    "properties": {
      "ai": {
        "type": "boolean"
      },
      "browser": {
        "type": "boolean"
      },
      "decisions": {
        "type": "boolean"
      },
      "discovery": {
        "type": "boolean"
      },
      "sync": {
        "type": "boolean"
      }
    },
    "required": [
      "sync",
      "discovery",
      "ai",
      "decisions",
      "browser"
    ],
    "type": "object"
  },
  "Card": {
    "additionalProperties": false,
    "properties": {
      "applicationRev": {
        "format": "int32",
        "type": "integer"
      },
      "bucket": {
        "enum": [
          "all",
          "match",
          "check",
          "flagged"
        ],
        "type": "string"
      },
      "closed": {
        "type": "boolean"
      },
      "first": {
        "type": "string"
      },
      "fit": {
        "$ref": "#/components/schemas/Fit"
      },
      "followUp": {
        "type": "string"
      },
      "id": {
        "type": "string"
      },
      "job": {
        "$ref": "#/components/schemas/Listing"
      },
      "nextAction": {
        "type": "string"
      },
      "rev": {
        "format": "int32",
        "type": "integer"
      },
      "seen": {
        "type": "string"
      },
      "source": {
        "type": "string"
      },
      "stage": {
        "enum": [
          "",
          "saved",
          "preparing",
          "applied",
          "interview",
          "offer",
          "rejected",
          "withdrawn",
          "dismissed"
        ],
        "type": "string"
      },
      "unconfirmed": {
        "type": "boolean"
      }
    },
    "required": [
      "bucket",
      "id",
      "rev",
      "source",
      "closed",
      "unconfirmed",
      "first",
      "seen",
      "job",
      "fit",
      "stage",
      "applicationRev",
      "followUp",
      "nextAction"
    ],
    "type": "object"
  },
  "Fit": {
    "additionalProperties": false,
    "properties": {
      "annualLow": {
        "format": "int64",
        "maximum": 1000000000,
        "minimum": 0,
        "type": "integer"
      },
      "conflicts": {
        "items": {
          "type": "string"
        },
        "type": "array"
      },
      "locationHit": {
        "maxLength": 120,
        "type": "string"
      },
      "preferredTitle": {
        "type": "boolean"
      },
      "reasons": {
        "items": {
          "type": "string"
        },
        "type": "array"
      },
      "regionHit": {
        "maxLength": 180,
        "type": "string"
      },
      "roleHit": {
        "type": "boolean"
      },
      "route": {
        "enum": [
          "local",
          "decisions",
          "responses",
          "review"
        ],
        "type": "string"
      },
      "score": {
        "format": "int64",
        "type": "integer"
      },
      "unknown": {
        "items": {
          "type": "string"
        },
        "type": "array"
      }
    },
    "required": [
      "score",
      "reasons",
      "unknown",
      "conflicts",
      "route"
    ],
    "type": "object"
  },
  "PortalTopic": {
    "additionalProperties": false,
    "properties": {
      "checked": {
        "type": "string"
      },
      "field": {
        "enum": [
          "title",
          "employer"
        ],
        "type": "string"
      },
      "term": {
        "maxLength": 70,
        "minLength": 1,
        "type": "string"
      }
    },
    "required": [
      "field",
      "term",
      "checked"
    ],
    "type": "object"
  },
  "ProfileInput": {
    "additionalProperties": false,
    "properties": {
      "candidate": {
        "$ref": "#/components/schemas/Candidate"
      },
      "id": {
        "maxLength": 36,
        "type": "string"
      },
      "rev": {
        "format": "int32",
        "minimum": 0,
        "type": "integer"
      }
    },
    "required": [
      "id",
      "rev",
      "candidate"
    ],
    "type": "object"
  },
  "Candidate": {
    "additionalProperties": false,
    "properties": {
      "email": {
        "maxLength": 200,
        "type": "string"
      },
      "facts": {
        "maxLength": 8000,
        "type": "string"
      },
      "headline": {
        "maxLength": 160,
        "type": "string"
      },
      "home": {
        "maxLength": 120,
        "type": "string"
      },
      "name": {
        "maxLength": 90,
        "minLength": 1,
        "type": "string"
      },
      "phone": {
        "maxLength": 45,
        "type": "string"
      },
      "preferences": {
        "maxLength": 1000,
        "type": "string"
      },
      "skills": {
        "maxLength": 500,
        "type": "string"
      }
    },
    "required": [
      "name",
      "headline",
      "home",
      "skills",
      "facts",
      "email",
      "phone",
      "preferences"
    ],
    "type": "object"
  },
  "ProfileSummary": {
    "additionalProperties": false,
    "properties": {
      "headline": {
        "type": "string"
      },
      "id": {
        "type": "string"
      },
      "name": {
        "type": "string"
      },
      "rev": {
        "format": "int32",
        "type": "integer"
      }
    },
    "required": [
      "id",
      "rev",
      "name",
      "headline"
    ],
    "type": "object"
  },
  "SearchSummary": {
    "additionalProperties": false,
    "properties": {
      "criteria": {
        "$ref": "#/components/schemas/Filter"
      },
      "found": {
        "format": "int32",
        "type": "integer"
      },
      "id": {
        "type": "string"
      },
      "pinned": {
        "type": "boolean"
      },
      "report": {
        "type": "string"
      },
      "rev": {
        "format": "int32",
        "type": "integer"
      },
      "started": {
        "type": "string"
      },
      "status": {
        "enum": [
          "queued",
          "running",
          "done",
          "partial",
          "failed",
          "cancelled"
        ],
        "type": "string"
      }
    },
    "required": [
      "id",
      "rev",
      "criteria",
      "pinned",
      "status",
      "report",
      "found",
      "started"
    ],
    "type": "object"
  },
  "Filter": {
    "additionalProperties": false,
    "properties": {
      "assist": {
        "type": "boolean"
      },
      "boards": {
        "items": {
          "$ref": "#/components/schemas/Board"
        },
        "maxItems": 64,
        "type": "array"
      },
      "cadence": {
        "enum": [
          "manual",
          "daily",
          "weekly"
        ],
        "type": "string"
      },
      "contract": {
        "enum": [
          "any",
          "full-time",
          "part-time",
          "contract",
          "internship",
          "temporary"
        ],
        "type": "string"
      },
      "currency": {
        "enum": [
          "EUR",
          "USD",
          "GBP",
          "CAD",
          "AUD",
          "CHF",
          "INR",
          "JPY",
          "BRL",
          "PLN",
          "SEK",
          "NOK",
          "DKK",
          "MXN",
          "SGD"
        ],
        "type": "string"
      },
      "exact": {
        "type": "boolean"
      },
      "exclude": {
        "maxLength": 360,
        "type": "string"
      },
      "location": {
        "maxLength": 120,
        "type": "string"
      },
      "name": {
        "maxLength": 70,
        "type": "string"
      },
      "onlyBoards": {
        "type": "boolean"
      },
      "portfolio": {
        "maxLength": 50,
        "type": "string"
      },
      "prefer": {
        "maxLength": 360,
        "type": "string"
      },
      "regions": {
        "maxLength": 180,
        "type": "string"
      },
      "require": {
        "maxLength": 360,
        "type": "string"
      },
      "role": {
        "maxLength": 1200,
        "minLength": 1,
        "type": "string"
      },
      "salary": {
        "format": "int64",
        "maximum": 1000000000,
        "minimum": 0,
        "type": "integer"
      },
      "strictLocation": {
        "type": "boolean"
      },
      "titleAny": {
        "maxLength": 250,
        "type": "string"
      },
      "titleOnly": {
        "type": "boolean"
      },
      "work": {
        "enum": [
          "any",
          "remote",
          "hybrid",
          "onsite"
        ],
        "type": "string"
      }
    },
    "required": [
      "role",
      "location",
      "work",
      "contract",
      "require",
      "prefer",
      "exclude",
      "currency",
      "salary",
      "cadence",
      "boards",
      "assist"
    ],
    "type": "object"
  },
  "Stats": {
    "additionalProperties": false,
    "properties": {
      "cached": {
        "format": "int64",
        "type": "integer"
      },
      "count": {
        "format": "int64",
        "type": "integer"
      },
      "input": {
        "format": "int64",
        "type": "integer"
      },
      "millis": {
        "format": "int64",
        "type": "integer"
      },
      "outcome": {
        "type": "string"
      },
      "output": {
        "format": "int64",
        "type": "integer"
      },
      "route": {
        "type": "string"
      }
    },
    "required": [
      "route",
      "outcome",
      "count",
      "millis",
      "input",
      "cached",
      "output"
    ],
    "type": "object"
  },
  "Selection": {
    "additionalProperties": false,
    "properties": {
      "bucket": {
        "enum": [
          "all",
          "match",
          "check",
          "flagged"
        ],
        "type": "string"
      },
      "dueOnly": {
        "type": "boolean"
      },
      "newOnly": {
        "type": "boolean"
      },
      "offset": {
        "format": "int32",
        "maximum": 1000000,
        "minimum": 0,
        "type": "integer"
      },
      "profile": {
        "maxLength": 36,
        "type": "string"
      },
      "search": {
        "maxLength": 36,
        "type": "string"
      },
      "source": {
        "maxLength": 145,
        "type": "string"
      },
      "term": {
        "maxLength": 1200,
        "type": "string"
      },
      "view": {
        "enum": [
          "discover",
          "shortlist",
          "pipeline",
          "review",
          "dismissed",
          "career",
          "training"
        ],
        "type": "string"
      }
    },
    "required": [
      "profile",
      "search",
      "view",
      "term",
      "offset"
    ],
    "type": "object"
  },
  "DirectoryQuery": {
    "additionalProperties": false,
    "properties": {
      "term": {
        "maxLength": 180,
        "type": "string"
      }
    },
    "required": [
      "term"
    ],
    "type": "object"
  }
} as const
export type ResponseName = "CareerProposal" | "CareerState" | "Catalog" | "Details" | "Directory" | "Feedback" | "InterviewAdvice" | "LessonState" | "Packet" | "Portfolios" | "Preview" | "Problem" | "QueuedCheck" | "Receipt" | "SearchUpdate" | "TrainingPlan" | "Workspace"
