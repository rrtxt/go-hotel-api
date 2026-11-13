import http from 'k6/http';
import { check } from 'k6';

const BASE_URL = __ENV.BASE_URL || 'http://localhost:8088';
const PROFILE = __ENV.PROFILE || 'load';
const MAX_HOTEL_ID = Number(__ENV.MAX_HOTEL_ID || 70000);
// realistic: check-ins cluster on the next few weeks and weekends, which is what
// lets a cache help. uniform: every date and stay length is equally likely, like
// the runs before 2026-11-13.
const DATE_MIX = __ENV.DATE_MIX || 'realistic';
if (DATE_MIX !== 'realistic' && DATE_MIX !== 'uniform') {
  throw new Error(`DATE_MIX must be realistic or uniform, got ${DATE_MIX}`);
}
// Tags every metric so each run can be picked separately in the k6 Grafana dashboard.
const TESTID = __ENV.TESTID || `${PROFILE}-${new Date().toISOString().slice(0, 19)}`;

// Requests per second over time. "target" is the rate reached at the end of each stage.
const profiles = {
  smoke: [
    { duration: '30s', target: 10 },
  ],
  load: [
    { duration: '30s', target: 20 },
    { duration: '1m', target: 50 },
    { duration: '1m', target: 50 },
    { duration: '1m', target: 100 },
    { duration: '1m', target: 100 },
    { duration: '1m', target: 200 },
    { duration: '1m', target: 200 },
    { duration: '30s', target: 0 },
  ],
  stress: [
    { duration: '1m', target: 100 },
    { duration: '2m', target: 400 },
    { duration: '2m', target: 800 },
    { duration: '30s', target: 0 },
  ],
};

export const options = {
  tags: { testid: TESTID, date_mix: DATE_MIX },
  scenarios: {
    mixed: {
      executor: 'ramping-arrival-rate',
      startRate: 1,
      timeUnit: '1s',
      preAllocatedVUs: 50,
      maxVUs: 1000,
      stages: profiles[PROFILE],
    },
  },
  thresholds: {
    http_req_failed: ['rate<0.01'],
    'http_req_duration{name:search}': ['p(95)<500'],
    'http_req_duration{name:hotel_detail}': ['p(95)<100'],
    'http_req_duration{name:hotel_prices}': ['p(95)<100'],
  },
};

// [keyword, weight]. Weighted towards the cities with the most hotels.
const locations = [
  ['Jakarta Pusat', 12],
  ['Jakarta Selatan', 11],
  ['Jakarta Barat', 8],
  ['Jakarta Utara', 6],
  ['Jakarta Timur', 5],
  ['jakarta', 3],
  ['Badung', 6],
  ['Surabaya', 6],
  ['Bandung', 6],
  ['Denpasar', 5],
  ['Yogyakarta', 5],
  ['Medan', 4],
  ['Semarang', 3],
  ['Makassar', 3],
  ['Malang', 3],
  ['Sleman', 2],
  ['Bogor', 2],
  ['Kepulauan Seribu', 1],
  ['Raja Ampat', 1],
  ['Toba', 1],
];
function pickLocation() {
  return pickWeighted(locations);
}

function pickWeighted(entries) {
  const total = entries.reduce((sum, [, w]) => sum + w, 0);
  let r = Math.random() * total;
  for (const [value, weight] of entries) {
    r -= weight;
    if (r <= 0) return value;
  }
  return entries[entries.length - 1][0];
}

// Real searches cluster on the next few weeks and on weekend check-ins (see
// DATE_MIX at the top).
// [first day ahead, last day ahead, share of searches]
const checkInWindows = [
  [1, 14, 0.5],
  [15, 45, 0.3],
  [46, 90, 0.2],
];
// Friday and Saturday check-ins, relative to other days.
const weekendWeight = 3;
// [nights, weight]
const nightsWeights = [
  [1, 30],
  [2, 35],
  [3, 20],
  [4, 10],
  [5, 5],
];

// [days ahead, weight]. Each window keeps its share; within a window, weekend
// days are weighted up.
const checkInWeights = checkInWindows.flatMap(([first, last, share]) => {
  const days = [];
  for (let offset = first; offset <= last; offset++) {
    const weekday = addDays(offset).getUTCDay();
    days.push([offset, weekday === 5 || weekday === 6 ? weekendWeight : 1]);
  }
  const windowWeight = days.reduce((sum, [, w]) => sum + w, 0);
  return days.map(([offset, w]) => [offset, (share * w) / windowWeight]);
});

function pickStay() {
  if (DATE_MIX === 'uniform') {
    return [randInt(1, 90), randInt(1, 5)];
  }
  return [pickWeighted(checkInWeights), pickWeighted(nightsWeights)];
}

function randInt(min, max) {
  return Math.floor(Math.random() * (max - min + 1)) + min;
}

function formatDate(d) {
  return d.toISOString().slice(0, 10);
}

function addDays(days) {
  const d = new Date();
  d.setUTCHours(0, 0, 0, 0);
  d.setUTCDate(d.getUTCDate() + days);
  return d;
}

function searchUrl() {
  const [checkInOffset, nights] = pickStay();

  const params = [
    `location=${encodeURIComponent(pickLocation())}`,
    `check_in=${formatDate(addDays(checkInOffset))}`,
    `check_out=${formatDate(addDays(checkInOffset + nights))}`,
    `sort=${Math.random() < 0.7 ? 'price_asc' : 'price_desc'}`,
    `page=${Math.random() < 0.8 ? 1 : randInt(2, 5)}`,
    'limit=20',
  ];

  const filter = Math.random();
  if (filter < 0.3) {
    params.push('max_price=500000');
  } else if (filter < 0.45) {
    params.push('min_price=500000', 'max_price=1500000');
  } else if (filter < 0.5) {
    params.push('min_price=2000000');
  }

  return `${BASE_URL}/search?${params.join('&')}`;
}

export default function () {
  const r = Math.random();

  if (r < 0.8) {
    const res = http.get(searchUrl(), { tags: { name: 'search' } });
    check(res, { 'search 200': (x) => x.status === 200 });
  } else if (r < 0.95) {
    const res = http.get(`${BASE_URL}/hotels/${randInt(1, MAX_HOTEL_ID)}`, { tags: { name: 'hotel_detail' } });
    check(res, { 'hotel 200': (x) => x.status === 200 });
  } else {
    const res = http.get(`${BASE_URL}/hotels/${randInt(1, MAX_HOTEL_ID)}/prices`, { tags: { name: 'hotel_prices' } });
    check(res, { 'prices 200': (x) => x.status === 200 });
  }
}
