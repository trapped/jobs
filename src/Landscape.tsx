// The masthead is decorative and scales without a remote image request.
export function Landscape() {
  return (
    <svg className="landscape" viewBox="0 0 640 218" preserveAspectRatio="xMaxYMax meet" aria-hidden>
      <defs>
        <linearGradient id="fade">
          <stop stopColor="white" stopOpacity="0" />
          <stop offset=".46" stopColor="white" />
        </linearGradient>
        <mask id="horizon">
          <rect width="640" height="218" fill="url(#fade)" />
        </mask>
        <linearGradient id="ice" x1="0" x2="0.5" y2="1">
          <stop stopColor="#d0e3ff" />
          <stop offset="1" stopColor="#a4c7fc" />
        </linearGradient>
      </defs>
      <g mask="url(#horizon)">
        <circle cx="492" cy="128" r="79" fill="#fffcf2" />
        <g fill="#fff" opacity=".8">
          <path d="M253 104h146l-43-4q-15-9-24-5-7-12-29 1l-9-1zM525 66h123V44q-16-3-31 13-27-4-38 4zM135 141h123l-29-6-21 2-23-9z" />
        </g>
        <path
          fill="#dbe9fe"
          d="M0 173l82-28 79 16 70-35 45 13 29-20 23 5 19-9 31 16 18-3 32 16 58-25 43 12 48-40 63 17v110H0z"
        />
        <path
          fill="url(#ice)"
          d="m0 184 108-16 66 8 82-33 45 7 28-14 40-3 36-32 19 14 25 3 35 25 32 5 66-39 58-20v129H0z"
        />
        <path fill="#eef5ff" d="m369 133 36-32 19 14 25 3 35 25-37-15-11-6 2 11-27-21 3 9-9-7-9 4-6-1z" />
        <path
          fill="#8db5f3"
          d="m50 218 117-30 65 1 36-20 59-4 49-18 17 2 12-6 21 3 19-14 34 8 42-19 26 6 36-25 21-4 36-27v147z"
        />
        <path fill="#759ee5" d="M196 218l99-32 74-8 47-14 64-9 35-22 16 2 22-11 38 3 49-20v111z" />
        <path fill="#5083d5" d="m280 218 117-23 42-16 34 3 37-14 28-4 24-19 22-1 35-20 21-5v99z" />
        <path fill="#3869bf" d="m390 218 72-20 54-5 54-24 41-9 29-19v77z" />
        <path fill="#204b9b" d="m497 218 60-16 32-19 51-13v48z" />
      </g>
      <g className="plane" transform="translate(417 23) rotate(-8)">
        <path
          d="M-308 77C-195-18-118 107-87 60S-164 18-116 56C-89 77-37 47 20 24"
          fill="none"
          stroke="#5482db"
          strokeWidth="1.6"
          strokeDasharray="5 6"
          strokeLinecap="round"
        />
        <path d="M0 20 76 0 30 33z" fill="#416eed" />
        <path d="m19 28 57-28-46 33-5 18z" fill="#183c9b" />
        <path d="M30 33 76 0 50 62z" fill="#2551cd" />
        <path d="m25 51 5-18 8 11z" fill="#0c296e" />
      </g>
    </svg>
  )
}
