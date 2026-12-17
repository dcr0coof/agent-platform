// The 256px square map is centred on the selected place at OSM zoom 8.
// Work in Web Mercator tile space so grid samples line up with the basemap.
export type Place = { name: string; latitude: number; longitude: number; admin1?: string; admin2?: string; country?: string };
export type Layer = "wind" | "rain" | "temp";
type Value = number | null;
type Sample = Record<Layer | "direction", Value>;
type Fields<T> = { temperature_2m: T; wind_speed_10m: T; wind_direction_10m: T; precipitation: T };
type Point = {
  current: Fields<Value> & { time: number; interval: number };
  hourly: Fields<Value[]> & { time: number[] };
  timezone: string;
};

const size = 256;
const rad = Math.PI / 180;
export const side = 5;
export const center = Math.floor(side * side / 2);

async function request(url: URL, signal: AbortSignal) {
  const response = await fetch(url, { signal, credentials: "omit", referrerPolicy: "no-referrer" });
  if (response.status === 429) throw new Error("天气服务请求过多，请稍后再试。");
  if (!response.ok) throw new Error("天气服务暂不可用，请稍后重试。");
  return response.json();
}

export async function locations(city: string, signal: AbortSignal): Promise<Place[]> {
  const url = new URL("https://geocoding-api.open-meteo.com/v1/search");
  url.search = new URLSearchParams({ name: city, language: "zh", count: "8" }).toString();
  const data = await request(url, signal);
  return (data.results || []).filter((p: Place) => p.name && Number.isFinite(p.latitude) &&
    Math.abs(p.latitude) < 84 && Number.isFinite(p.longitude) && Math.abs(p.longitude) <= 180);
}

function mapGrid(place: Place) {
  const x = (place.longitude + 180) / 360 * size - .5;
  const y = (1 - Math.asinh(Math.tan(place.latitude * rad)) / Math.PI) / 2 * size - .5;
  const tiles = [];
  for (let j = Math.floor(y); j < y + 1; j++) {
    for (let i = Math.floor(x); i < x + 1; i++) {
      tiles.push({ url: "https://tile.openstreetmap.org/8/" + ((i + size) % size) + "/" + j + ".png",
        left: (i - x) * 100 + "%", top: (j - y) * 100 + "%" });
    }
  }
  const latitude = [], longitude = [];
  for (let row = 0; row < side; row++) {
    const lat = Math.atan(Math.sinh(Math.PI * (1 - 2 * (y + row / (side - 1)) / size))) / rad;
    for (let col = 0; col < side; col++) {
      latitude.push(lat.toFixed(4));
      const lon = (x + col / (side - 1)) * 360 / size - 180;
      longitude.push((((lon + 540) % 360) - 180).toFixed(4));
    }
  }
  return { tiles, latitude: latitude.join(","), longitude: longitude.join(",") };
}

function sample(point: Point, time: number, now: boolean): Sample {
  const index = now ? -1 : point.hourly.time.indexOf(time);
  function value(key: keyof Fields<Value>, min = 0, max = Infinity) {
    const n = now ? point.current.time === time ? point.current[key] : null : point.hourly[key]?.[index];
    return typeof n === "number" && Number.isFinite(n) && n >= min && n <= max ? n : null;
  }
  return { temp: value("temperature_2m", -100, 80), wind: value("wind_speed_10m"),
    direction: value("wind_direction_10m", 0, 360), rain: value("precipitation") };
}

export async function forecast(place: Place, signal: AbortSignal) {
  const grid = mapGrid(place);
  const url = new URL("https://api.open-meteo.com/v1/forecast");
  const fields = "temperature_2m,precipitation,wind_speed_10m,wind_direction_10m";
  url.search = new URLSearchParams({ latitude: grid.latitude, longitude: grid.longitude,
    current: fields, hourly: fields, forecast_hours: "26", timezone: "auto", timeformat: "unixtime" }).toString();
  const points: Point[] = await request(url, signal);
  if (!Array.isArray(points) || points.length !== side * side || points.some(p =>
      !p?.current || !Array.isArray(p.hourly?.time))) throw new Error("气象网格不完整，请重新加载。");
  const { current, hourly, timezone } = points[center];
  if (!Number.isFinite(current.time) || !timezone || !hourly.time.some(t => t > current.time))
    throw new Error("缺少目的地预报时间，请重新加载。");
  const clock = new Intl.DateTimeFormat("zh-CN", { timeZone: timezone, month:"2-digit",day:"2-digit",
    hour: "2-digit", minute:"2-digit", hourCycle:"h23" });
  const next = hourly.time.find(t => t > current.time)!;
  // Preserve missing hours rather than moving later observations into a gap.
  const times = [current.time, ...Array.from({length:24}, (_, i) => next + i * 3600)];
  const frames = times.map((time, i) => ({ label: clock.format(time * 1000),
    samples: points.map(p => sample(p, time, i === 0)) }));
  return { frames, tiles: grid.tiles, timezone, timestamp: current.time, interval: current.interval / 60 };
}

export function windName(degrees: Value) {
  if (degrees === null) return "风向未知";
  return ["北","东北","东","东南","南","西南","西","西北"][Math.round(degrees/45)%8] + "风";
}

export const scales = {
  wind: { stops: [0, 10, 20, 40, 60], colors: ["#c5e5ed","#62c7bc","#317eaa","#795fae","#c44f84"], unit:"km/h" },
  rain: { stops: [0, .1, 1, 5, 15], colors: ["#edf3f5","#8ed2fa","#369ee5","#4856c9","#993e96"], unit:"mm" },
  temp: { stops: [-10, 0, 10, 20, 30, 40], colors: ["#6655be","#3789d7","#52bdb9","#e8d861","#f58a42","#cc3746"], unit:"°C" },
};

// Interpolate colours only for visualization. Numeric readouts use the
// original city sample. Never fill in a missing corner of the grid.
export function paint(canvas: HTMLCanvasElement, samples: Sample[], layer: Layer) {
  const ctx = canvas.getContext("2d");
  if (!ctx) return;
  const {stops, colors} = scales[layer];
  const rgb = colors.map(c => [1,3,5].map(i => parseInt(c.slice(i,i+2),16)));
  const n = canvas.width;
  const image = ctx.createImageData(n,n);
  for (let y=0;y<n;y++) for (let x=0;x<n;x++) {
    const a = x*(side-1)/n, b = y*(side-1)/n;
    const dx = a%1, dy = b%1;
    const start = Math.floor(a) + Math.floor(b)*side;
    const p = samples[start][layer], q = samples[start+1][layer];
    const r = samples[start+side][layer], s = samples[start+side+1][layer];
    if (p===null || q===null || r===null || s===null) continue;
    const v = (p*(1-dx)+q*dx)*(1-dy) + (r*(1-dx)+s*dx)*dy;
    let k = 0;
    while (k < stops.length-2 && v > stops[k+1]) k++;
    const t = Math.min(1,Math.max(0,(v-stops[k])/(stops[k+1]-stops[k])));
    const offset = 4*(y*n+x);
    for (let c=0;c<3;c++) image.data[offset+c] = rgb[k][c]*(1-t)+rgb[k+1][c]*t;
    image.data[offset+3] = layer==="rain" && v===0 ? 0 : 155;
  }
  ctx.putImageData(image,0,0);
}
