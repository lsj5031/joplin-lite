//! Joplin Lite — a short motion-graphics promo rendered with fframes.
//!
//! The film is a designed animation, not a screen recording. It uses the
//! homepage's dark forest palette and the app's Field Notes light tokens,
//! with Overpass and Overpass Mono, and real Round 10 app screenshots.
//!
//! Scenes (1920x1080, 30 fps, silent):
//!   Opening -> Writing -> Finding -> History -> Sync -> Appearance -> Closing
use fframes::{
    AnimateRuntimeInput, AudioMap, Color, Duration, FFramesContext, FontQuery, Frame, Overlap,
    Scene, Scenes, Svgr, Transform, Video,
    animation::{AnimationRuntime, Easing},
    include_media_dir,
    media::PreloadedImageData,
};
use std::sync::{Arc, LazyLock};

include_media_dir!(pub struct PromoMedia, "media");

pub const WIDTH: usize = 1920;
pub const HEIGHT: usize = 1080;

const FPS: usize = 30;

// ---- Palette: homepage (site/style.css) + app Field Notes light tokens ----
const STAGE_BASE: &str = "#101410";
const STAGE_SUNKEN: &str = "#151B14";
const STAGE_CARD: &str = "#20271F";
const STAGE_INK: &str = "#E8ECDF";
const STAGE_SOFT: &str = "#AFBAA5";
const STAGE_LINE: &str = "#364130";
const STAGE_LINE_STRONG: &str = "#67765C";
const STAGE_ACCENT: &str = "#C1D2AD";

const APP_WINDOW: &str = "#DEE6D8";
const APP_PAPER: &str = "#F9FAF5";
const APP_SUNKEN: &str = "#E9EEE3";
const APP_CARD: &str = "#FCFCF8";
const APP_INK: &str = "#344238";
const APP_SOFT: &str = "#566450";
const APP_HAIRLINE: &str = "#DCE3D6";
const APP_ROUTE: &str = "#566C4A";
const APP_MOSS: &str = "#276B43";

// ---- Typography ----
const SANS: &str = "Overpass";
const MONO: &str = "Overpass Mono";

// ---- Shared grid ----
const MARGIN_X: f32 = 144.0;
const TEXT_W: usize = 560;

const APP_X: f32 = 768.0;
const APP_Y: f32 = 243.0;
const APP_W: f32 = 1008.0;
const APP_H: f32 = 594.0;
const APP_R: f32 = 18.0;

// ---- Pacing ----
const OVERLAP: f32 = 0.35;
const OPEN_LEN: f32 = 4.8;
const WRITE_LEN: f32 = 7.8;
const FIND_LEN: f32 = 5.4;
const HISTORY_LEN: f32 = 5.6;
const SYNC_LEN: f32 = 7.2;
const THEME_LEN: f32 = 3.8;
const CLOSE_LEN: f32 = 5.2;

/// Fast start, then settle: entrances and fades.
static FADE: LazyLock<AnimationRuntime> =
    LazyLock::new(|| AnimationRuntime::new(0.35, &Easing::EaseOut));
static SWITCH: LazyLock<AnimationRuntime> =
    LazyLock::new(|| AnimationRuntime::new(0.2, &Easing::EaseOut));
static ENTER: LazyLock<AnimationRuntime> =
    LazyLock::new(|| AnimationRuntime::new(0.55, &Easing::EaseOut));
static SPRING: LazyLock<AnimationRuntime> = LazyLock::new(|| {
    AnimationRuntime::new(0.8, &Easing::Spring { mass: 1.0, stiffness: 210.0, damping: 22.0 })
});
static DRIFT: LazyLock<AnimationRuntime> =
    LazyLock::new(|| AnimationRuntime::new(4.2, &Easing::EaseInOut));
static WIPE: LazyLock<AnimationRuntime> =
    LazyLock::new(|| AnimationRuntime::new(1.1, &Easing::EaseInOut));

fn val(frame: &Frame, start: f32, from: f32, to: f32, rt: &'static AnimationRuntime) -> f32 {
    frame.animate_runtime(AnimateRuntimeInput {
        on_second: start,
        from,
        to,
        animation_runtime: rt,
    })
}

/// Entrance progress 0..1 and an eased upward offset for a short rise.
fn rise(frame: &Frame, start: f32, distance: f32, rt: &'static AnimationRuntime) -> (f32, f32) {
    let v = val(frame, start, 0.0, 1.0, rt);
    (v, (1.0 - v) * distance)
}

/// Largest size up to `preferred` at which `text` fits `max_width`.
fn fit_size<'a>(
    frame: &mut Frame,
    ctx: &FFramesContext<'a, '_>,
    text: &'a str,
    preferred: usize,
    max_width: usize,
    weight: u16,
) -> usize {
    let mut size = preferred;
    loop {
        let font = FontQuery { family: SANS, size, weight, ..Default::default() };
        match frame.text_width(ctx, font, text) {
            Some(width) if width > max_width && size > 28 => size -= 2,
            _ => return size,
        }
    }
}

fn fit_lines<'a>(
    frame: &mut Frame,
    ctx: &FFramesContext<'a, '_>,
    lines: &[&'a str],
    preferred: usize,
    max_width: usize,
    weight: u16,
) -> usize {
    lines
        .iter()
        .map(|line| fit_size(frame, ctx, line, preferred, max_width, weight))
        .min()
        .unwrap_or(preferred)
}

fn scene_alpha(frame: &Frame, local_len: f32, is_first: bool, is_last: bool) -> f32 {
    let t = frame.seconds();
    let fade_in = if is_first { 1.0 } else if t < OVERLAP { val(frame, 0.0, 0.0, 1.0, &FADE) } else { 1.0 };
    let fade_out = if is_last || is_first && local_len <= OVERLAP {
        1.0
    } else if t > local_len - OVERLAP {
        val(frame, local_len - OVERLAP, 1.0, 0.0, &FADE)
    } else {
        1.0
    };
    fade_in * fade_out
}

/// Small dark keycap in the left column's top corner: "⌘E" / "⌘K".
fn keycap<'a>(
    cap: &'a str,
    alpha: f32,
    press: f32,
) -> Svgr<'a> {
    let x = 620.0;
    let y = 366.0 + press * 3.0;
    let shadow_y = y + 4.0;
    fframes::svgr!(
        <g opacity={alpha}>
            <rect x={x} y={shadow_y} width="84" height="50" rx="10" fill="#050A07" opacity="0.55" />
            <rect x={x} y={y} width="84" height="50" rx="10" fill={STAGE_CARD} stroke={STAGE_LINE_STRONG} stroke-width="1.5" />
            <text x={x + 42.0} y={y + 34.0} text-anchor="middle" font-family={MONO} font-weight="500" font-size="28" fill={STAGE_ACCENT}>{cap}</text>
        </g>
    )
}

fn kicker_and_rule<'a>(
    frame: &Frame,
    kicker: &'a str,
    start: f32,
) -> (Svgr<'a>, Svgr<'a>) {
    let (ka, ky) = rise(frame, start, 14.0, &ENTER);
    let (ra, _) = rise(frame, start + 0.12, 8.0, &ENTER);
    let k = fframes::svgr!(
        <g opacity={ka} transform={Transform::translate(0, ky)}>
            <text x={MARGIN_X} y="400" font-family={MONO} font-weight="600" font-size="28" letter-spacing="2.2" fill={STAGE_ACCENT}>{kicker}</text>
        </g>
    );
    let rule_w = 52.0 * ra;
    let r = fframes::svgr!(
        <rect x={MARGIN_X} y="424" width={ruler_w(rule_w)} height="2" rx="1" fill={STAGE_LINE_STRONG} />
    );
    (k, r)
}

fn ruler_w(w: f32) -> f32 {
    w.max(0.5)
}

/// The rounded screenshot card: shadow, clipped image with optional inward
/// zoom, border. Children are drawn inside the clipped image coordinates.
fn screenshot_card<'a>(
    href: Arc<PreloadedImageData>,
    id: &'a str,
    zoom: f32,
    focus_x: f32,
    focus_y: f32,
    children: Vec<Svgr<'a>>,
) -> Svgr<'a> {
    let cx = APP_X + APP_W * focus_x;
    let cy = APP_Y + APP_H * focus_y;
    let tx = cx * (1.0 - zoom);
    let ty = cy * (1.0 - zoom);
    let clip_id = format!("clip-{id}");
    let shadow_id = format!("shadow-{id}");
    fframes::svgr!(
        <g>
            <defs>
                <clipPath id={clip_id.clone()}>
                    <rect x={APP_X} y={APP_Y} width={APP_W} height={APP_H} rx={APP_R} />
                </clipPath>
                <filter id={shadow_id.clone()} x="-20%" y="-20%" width="140%" height="150%">
                    <feGaussianBlur stdDeviation="24" />
                </filter>
            </defs>
            <rect x={APP_X + 4.0} y={APP_Y + 22.0} width={APP_W - 8.0} height={APP_H} rx="24" fill="#050A07" opacity="0.55" filter={format!("url(#{shadow_id})")} />
            <g clip-path={format!("url(#{clip_id})")}>
                <g transform={format!("translate({tx} {ty}) scale({zoom})")}>
                    <image href={href} x={APP_X} y={APP_Y} width={APP_W} height={APP_H} preserveAspectRatio="none" />
                    {children}
                </g>
            </g>
            <rect x={APP_X} y={APP_Y} width={APP_W} height={APP_H} rx={APP_R} fill="none" stroke={STAGE_LINE_STRONG} stroke-width="1.5" opacity="0.8" />
        </g>
    )
}

fn app_chip<'a>(
    x: f32,
    y: f32,
    label: &'a str,
    active: bool,
) -> Svgr<'a> {
    let fill = if active { "#D5DDD0" } else { APP_SUNKEN };
    let ink = if active { APP_INK } else { APP_SOFT };
    fframes::svgr!(
        <g>
            <rect x={x} y={y} width="174" height="40" rx="6" fill={fill} />
            <text x={x + 14.0} y={y + 27.0} font-family={SANS} font-weight="500" font-size="24" fill={ink}>{label}</text>
        </g>
    )
}

// ---------------------------------------------------------------------------
// 1. Opening — name and one line.
// ---------------------------------------------------------------------------
#[derive(Debug)]
struct Opening<'a> {
    media: &'a PromoMedia,
}

impl Scene for Opening<'_> {
    fn duration(&self) -> Duration<'_> {
        Duration::Seconds(OPEN_LEN)
    }

    fn name(&self) -> &'static str {
        "Opening"
    }

    fn render_frame<'a>(&'a self, mut frame: Frame, ctx: &FFramesContext<'a, '_>) -> Svgr<'a> {
        let alpha = scene_alpha(&frame, OPEN_LEN, true, false);

        let title_size = fit_size(&mut frame, ctx, "Joplin Lite", 128, TEXT_W, 600);
        let sub_lines = [
            "A fast, local-first Markdown",
            "notebook that syncs across devices.",
        ];
        let sub_size = fit_lines(&mut frame, ctx, &sub_lines, 38, TEXT_W, 400);
        let accent_size = fit_size(&mut frame, ctx, "No account needed.", 38, TEXT_W, 600);

        // The opening is already composed on frame 0. After a short hold, the
        // app window breathes in with a slow, tiny zoom.
        let zoom = 1.0 + 0.022 * val(&frame, 0.45, 0.0, 1.0, &DRIFT);

        let card = screenshot_card(
            self.media.workspace_png.href(),
            "open",
            zoom,
            0.5,
            0.5,
            vec![],
        );

        fframes::svgr!(
            <g opacity={alpha}>
                {card}
                <text x={MARGIN_X} y="470" font-family={SANS} font-weight="600" font-size={title_size} letter-spacing="-3" fill={APP_PAPER}>"Joplin Lite"</text>
                <text x={MARGIN_X} y="552" font-family={SANS} font-weight="400" font-size={sub_size} fill={STAGE_INK}>{sub_lines[0]}</text>
                <text x={MARGIN_X} y={552.0 + sub_size as f32 * 1.28} font-family={SANS} font-weight="400" font-size={sub_size} fill={STAGE_INK}>{sub_lines[1]}</text>
                <text x={MARGIN_X} y={552.0 + sub_size as f32 * 2.62} font-family={SANS} font-weight="600" font-size={accent_size} fill={STAGE_ACCENT}>"No account needed."</text>
            </g>
        )
    }
}

// ---------------------------------------------------------------------------
// 2. Writing — type Markdown, then press ⌘E to preview the finished page.
// ---------------------------------------------------------------------------
const SOURCE_LINES: [&str; 8] = [
    "## Along the waterfront",
    "",
    "Take the long way home.",
    "",
    "- Bring the field notebook",
    "- Stop for coffee",
    "",
    "> Make room for the things you notice.",
];

#[derive(Debug)]
struct Writing;

impl Scene for Writing {
    fn duration(&self) -> Duration<'_> {
        Duration::Seconds(WRITE_LEN)
    }

    fn name(&self) -> &'static str {
        "Writing"
    }

    fn overlap(&self) -> Overlap {
        Overlap::Previous(OVERLAP)
    }

    fn render_frame<'a>(&'a self, mut frame: Frame, ctx: &FFramesContext<'a, '_>) -> Svgr<'a> {
        let local = frame.seconds();
        let len = WRITE_LEN + OVERLAP;
        let alpha = scene_alpha(&frame, len, false, false);

        let h1 = ["Markdown in.", "A page out."];
        let head_size = fit_lines(&mut frame, ctx, &h1, 92, TEXT_W, 600);
        let sub = ["Notes save as you type.", "Press ⌘E to preview the page."];
        let sub_size = fit_lines(&mut frame, ctx, &sub, 32, TEXT_W, 400);

        // Typing schedule, in scene-local seconds.
        let type_start = 0.9;
        let type_dur = 3.7;
        let key_t = type_start + type_dur + 0.45;
        let preview_t = key_t + 0.14;
        // Source fades out first, then the typeset page fades in, so the two
        // text blocks are never visible on top of each other.
        let pv_out = val(&frame, preview_t, 0.0, 1.0, &SWITCH);
        let pv = val(&frame, preview_t + 0.2, 0.0, 1.0, &FADE);
        let cap_in = val(&frame, 0.1, 0.0, 1.0, &ENTER);
        let press = val(&frame, key_t, 0.0, 1.0, &SPRING) * (1.0 - val(&frame, key_t + 0.35, 0.0, 1.0, &FADE));

        let total_chars: usize = SOURCE_LINES.iter().map(|l| l.chars().count()).sum::<usize>()
            + SOURCE_LINES.len() - 1;
        let p = ((local - type_start) / type_dur).clamp(0.0, 1.0);
        let typed = (p * total_chars as f32).floor() as usize;

        // Walk the source lines and find the caret line / column.
        let mut remaining = typed;
        let mut caret_line = 0usize;
        let mut caret_col = 0usize;
        for (i, line) in SOURCE_LINES.iter().enumerate() {
            let n = line.chars().count();
            if remaining <= n {
                caret_line = i;
                caret_col = remaining;
                break;
            }
            remaining -= n;
            if remaining == 0 {
                caret_line = i;
                caret_col = n;
                break;
            }
            remaining -= 1;
            caret_line = i + 1;
            caret_col = 0;
        }
        if caret_line >= SOURCE_LINES.len() {
            caret_line = SOURCE_LINES.len() - 1;
            caret_col = SOURCE_LINES[caret_line].chars().count();
        }

        let line_x = APP_X + 38.0;
        let first_baseline = APP_Y + 232.0;
        let line_step = 43.0;
        let body_size = 30usize;
        let code_font = FontQuery { family: SANS, size: body_size, weight: 400, ..Default::default() };

        // Editor lines up to the caret line.
        let mut editor_lines: Vec<Svgr<'a>> = Vec::new();
        for (i, line) in SOURCE_LINES.iter().enumerate() {
            if i > caret_line {
                break;
            }
            let n = line.chars().count();
            let visible = if i < caret_line { n } else { caret_col.min(n) };
            let y = first_baseline + i as f32 * line_step;

            let marker_chars = if line.starts_with("## ") {
                2
            } else if line.starts_with("- ") || line.starts_with("> ") {
                1
            } else {
                0
            };
            let marker_visible = visible.min(marker_chars);
            let marker: String = line.chars().take(marker_visible).collect();
            let rest: String = line.chars().skip(marker_chars).take(visible.saturating_sub(marker_chars)).collect();
            let line_svg = fframes::svgr!(
                <text x={line_x} y={y} font-family={SANS} font-weight="400" font-size={body_size} fill={APP_INK}>
                    <tspan fill={APP_MOSS}>{marker}</tspan>{rest}
                </text>
            );
            editor_lines.push(line_svg);
        }

        // Caret position measured from the same visible prefix.
        let caret_line_text = SOURCE_LINES.get(caret_line).copied().unwrap_or("");
        let prefix: String = caret_line_text.chars().take(caret_col).collect();
        // text_width borrows for the scene lifetime; the prefix is a short,
        // bounded string (one per typing frame) so leaking it is harmless.
        let prefix_static: &'a str = Box::leak(prefix.into_boxed_str());
        let prefix_w = frame.text_width(ctx, code_font, prefix_static).unwrap_or(0) as f32;
        let caret_x = line_x + prefix_w + 2.0;
        let caret_y = first_baseline + caret_line as f32 * line_step;
        let typing_now = local >= type_start && local <= type_start + type_dur;
        let blink = if typing_now {
            1.0
        } else {
            0.35 + 0.65 * ((local * 5.6).sin() * 0.5 + 0.5)
        };
        // Once the last character is typed, retire the caret so it never sits
        // on the final punctuation before the preview switches in.
        let caret = if local >= type_start + type_dur {
            fframes::svgr!(<g />)
        } else {
            fframes::svgr!(
                <rect x={caret_x} y={caret_y - 27.0} width="2.4" height="34" rx="1.2" fill={APP_ROUTE} opacity={blink} />
            )
        };

        // Preview block (typeset).
        let preview_x = APP_X + 38.0;
        let preview_svg = fframes::svgr!(
            <g opacity={pv}>
                <text x={preview_x} y={APP_Y + 224.0} font-family={SANS} font-weight="600" font-size="42" letter-spacing="-0.5" fill={APP_INK}>"Along the waterfront"</text>
                <text x={preview_x} y={APP_Y + 290.0} font-family={SANS} font-weight="400" font-size="30" fill={APP_INK}>"Take the long way home."</text>
                <circle cx={preview_x + 7.0} cy={APP_Y + 341.0} r="4.5" fill={APP_INK} />
                <text x={preview_x + 26.0} y={APP_Y + 352.0} font-family={SANS} font-weight="400" font-size="30" fill={APP_INK}>"Bring the field notebook"</text>
                <circle cx={preview_x + 7.0} cy={APP_Y + 393.0} r="4.5" fill={APP_INK} />
                <text x={preview_x + 26.0} y={APP_Y + 404.0} font-family={SANS} font-weight="400" font-size="30" fill={APP_INK}>"Stop for coffee"</text>
                <rect x={preview_x} y={APP_Y + 444.0} width="4" height="54" rx="2" fill={APP_ROUTE} opacity="0.7" />
                <text x={preview_x + 24.0} y={APP_Y + 478.0} font-family={SANS} font-weight="400" font-size="30" fill={APP_INK}>"Make room for the things you notice."</text>
            </g>
        );
        let editor_group = fframes::svgr!(
            <g opacity={1.0 - pv_out}>
                {editor_lines}
                {caret}
            </g>
        );

        // The note-app window, drawn from the app's light Field Notes tokens.
        let wl_x = APP_X + 25.0;
        let wl_y = APP_Y + 27.0;
        let window_chrome = fframes::svgr!(
            <g>
                <rect x={APP_X} y={APP_Y} width={APP_W} height={APP_H} rx={APP_R} fill={APP_WINDOW} />
                <circle cx={wl_x} cy={wl_y} r="6.5" fill="#FF5F57" />
                <circle cx={wl_x + 21.0} cy={wl_y} r="6.5" fill="#FEBC2E" />
                <circle cx={wl_x + 42.0} cy={wl_y} r="6.5" fill="#28C840" />
                <rect x={APP_X + 12.0} y={APP_Y + 46.0} width={APP_W - 24.0} height={APP_H - 58.0} rx="12" fill={APP_CARD} stroke={APP_HAIRLINE} stroke-width="1.5" />
                {app_chip(APP_X + 32.0, APP_Y + 64.0, "Getting started", false)}
                <text x={APP_X + 228.0} y={APP_Y + 92.0} font-family={SANS} font-weight="500" font-size="24" fill={APP_SOFT}>"#"</text>
                <text x={APP_X + 258.0} y={APP_Y + 92.0} font-family={MONO} font-weight="500" font-size="22" fill={APP_SOFT}>"13:16"</text>
                <rect x={APP_X + 790.0} y={APP_Y + 64.0} width="128" height="40" rx="6" fill={if press > 0.2 { "#D5DDD0" } else { APP_SUNKEN }} />
                <text x={APP_X + 854.0} y={APP_Y + 92.0} text-anchor="middle" font-family={SANS} font-weight="500" font-size="24" fill={if press > 0.2 { APP_INK } else { APP_SOFT }} opacity={1.0 - pv_out}>"Preview"</text>
                <text x={APP_X + 854.0} y={APP_Y + 92.0} text-anchor="middle" font-family={SANS} font-weight="500" font-size="24" fill={if press > 0.2 { APP_INK } else { APP_SOFT }} opacity={pv}>"Edit"</text>
                <rect x={APP_X + 930.0} y={APP_Y + 64.0} width="44" height="40" rx="6" fill={APP_SUNKEN} />
                <text x={APP_X + 952.0} y={APP_Y + 92.0} text-anchor="middle" font-family={SANS} font-weight="600" font-size="24" fill={APP_SOFT}>"…"</text>
                <text x={APP_X + 38.0} y={APP_Y + 164.0} font-family={SANS} font-weight="600" font-size="46" letter-spacing="-0.5" fill={APP_INK}>"Sunday plans"</text>
                {editor_group}
                {preview_svg}
            </g>
        );

        let card = card_without_image(APP_X, APP_Y, APP_W, APP_H, APP_R, "write", window_chrome);

        let (kick, rule) = kicker_and_rule(&frame, "01 · WRITE", 0.12);
        let (t1a, t1y) = rise(&frame, 0.22, 18.0, &ENTER);
        let (t2a, t2y) = rise(&frame, 0.31, 18.0, &ENTER);
        let (sa, sy) = rise(&frame, 0.44, 14.0, &ENTER);
        let cap_alpha = val(&frame, 0.55, 0.0, 1.0, &ENTER);
        let cap_press = val(&frame, key_t, 0.0, 1.0, &SPRING) * (1.0 - val(&frame, key_t + 0.4, 0.0, 1.0, &FADE));
        let cap = keycap("⌘E", cap_alpha, cap_press);

        fframes::svgr!(
            <g opacity={alpha}>
                {card}
                {kick}
                {rule}
                <g opacity={t1a * cap_in + (1.0 - cap_in) * t1a} transform={Transform::translate(0, t1y)}>
                    <text x={MARGIN_X} y="510" font-family={SANS} font-weight="600" font-size={head_size} letter-spacing="-2.5" fill={APP_PAPER}>{h1[0]}</text>
                </g>
                <g opacity={t2a} transform={Transform::translate(0, t2y)}>
                    <text x={MARGIN_X} y={510.0 + head_size as f32 * 1.08} font-family={SANS} font-weight="600" font-size={head_size} letter-spacing="-2.5" fill={APP_PAPER}>{h1[1]}</text>
                </g>
                <g opacity={sa} transform={Transform::translate(0, sy)}>
                    <text x={MARGIN_X} y="676" font-family={SANS} font-weight="400" font-size={sub_size} fill={STAGE_SOFT}>{sub[0]}</text>
                    <text x={MARGIN_X} y="720" font-family={SANS} font-weight="400" font-size={sub_size} fill={STAGE_SOFT}>{sub[1]}</text>
                </g>
                {cap}
            </g>
        )
    }
}

fn card_without_image<'a>(
    x: f32,
    y: f32,
    w: f32,
    h: f32,
    r: f32,
    id: &'a str,
    content: Svgr<'a>,
) -> Svgr<'a> {
    let clip_id = format!("clip-{id}");
    let shadow_id = format!("shadow-{id}");
    fframes::svgr!(
        <g>
            <defs>
                <clipPath id={clip_id.clone()}>
                    <rect x={x} y={y} width={w} height={h} rx={r} />
                </clipPath>
                <filter id={shadow_id.clone()} x="-20%" y="-20%" width="140%" height="150%">
                    <feGaussianBlur stdDeviation="24" />
                </filter>
            </defs>
            <rect x={x + 4.0} y={y + 22.0} width={w - 8.0} height={h} rx="24" fill="#050A07" opacity="0.55" filter={format!("url(#{shadow_id})")} />
            <g clip-path={format!("url(#{clip_id})")}>
                {content}
            </g>
            <rect x={x} y={y} width={w} height={h} rx={r} fill="none" stroke={STAGE_LINE_STRONG} stroke-width="1.5" opacity="0.8" />
        </g>
    )
}

// ---------------------------------------------------------------------------
// 3. Finding — real search screenshot, ⌘K keycap, result ring and gentle push.
// ---------------------------------------------------------------------------
#[derive(Debug)]
struct Finding<'a> {
    media: &'a PromoMedia,
}

impl Scene for Finding<'_> {
    fn duration(&self) -> Duration<'_> {
        Duration::Seconds(FIND_LEN)
    }

    fn name(&self) -> &'static str {
        "Finding"
    }

    fn overlap(&self) -> Overlap {
        Overlap::Previous(OVERLAP)
    }

    fn render_frame<'a>(&'a self, mut frame: Frame, ctx: &FFramesContext<'a, '_>) -> Svgr<'a> {
        let len = FIND_LEN + OVERLAP;
        let alpha = scene_alpha(&frame, len, false, false);

        let h1 = ["Find any note.", "Just type."];
        let head_size = fit_lines(&mut frame, ctx, &h1, 92, TEXT_W, 600);
        let sub = ["Type a word. The list filters", "as you go."];
        let sub_size = fit_lines(&mut frame, ctx, &sub, 32, TEXT_W, 400);

        let z = 1.01 + 0.05 * val(&frame, 0.45, 0.0, 1.0, &DRIFT);
        let ring_p = val(&frame, 1.0, 0.0, 1.0, &ENTER);
        // First result row in the 1280x754 window, expressed in card space.
        let rx = APP_X + 289.0 / 1280.0 * APP_W - 4.0;
        let ry = APP_Y + (170.0 - 33.0) / 754.0 * APP_H - 4.0;
        let rw = 274.0 / 1280.0 * APP_W + 8.0;
        let rh = 36.0 / 754.0 * APP_H + 8.0;
        let ring = fframes::svgr!(
            <rect x={rx} y={ry} width={rw} height={rh} rx="8" fill="none" stroke={APP_ROUTE} stroke-width="2.5" opacity={ring_p * 0.9} />
        );

        let card = screenshot_card(
            self.media.search_png.href(),
            "find",
            z,
            0.27,
            0.34,
            vec![ring],
        );

        let (kick, rule) = kicker_and_rule(&frame, "02 · FIND", 0.14);
        let (t1a, t1y) = rise(&frame, 0.24, 18.0, &ENTER);
        let (t2a, t2y) = rise(&frame, 0.33, 18.0, &ENTER);
        let (sa, sy) = rise(&frame, 0.46, 14.0, &ENTER);
        let cap_alpha = val(&frame, 0.55, 0.0, 1.0, &ENTER);
        let cap_press = val(&frame, 0.95, 0.0, 1.0, &SPRING) * (1.0 - val(&frame, 1.35, 0.0, 1.0, &FADE));
        let cap = keycap("⌘K", cap_alpha, cap_press);

        fframes::svgr!(
            <g opacity={alpha}>
                {card}
                {kick}
                {rule}
                <g opacity={t1a} transform={Transform::translate(0, t1y)}>
                    <text x={MARGIN_X} y="510" font-family={SANS} font-weight="600" font-size={head_size} letter-spacing="-2.5" fill={APP_PAPER}>{h1[0]}</text>
                </g>
                <g opacity={t2a} transform={Transform::translate(0, t2y)}>
                    <text x={MARGIN_X} y={510.0 + head_size as f32 * 1.08} font-family={SANS} font-weight="600" font-size={head_size} letter-spacing="-2.5" fill={APP_PAPER}>{h1[1]}</text>
                </g>
                <g opacity={sa} transform={Transform::translate(0, sy)}>
                    <text x={MARGIN_X} y="676" font-family={SANS} font-weight="400" font-size={sub_size} fill={STAGE_SOFT}>{sub[0]}</text>
                    <text x={MARGIN_X} y="720" font-family={SANS} font-weight="400" font-size={sub_size} fill={STAGE_SOFT}>{sub[1]}</text>
                </g>
                {cap}
            </g>
        )
    }
}

// ---------------------------------------------------------------------------
// 4. History — real note-history screenshot, version chips and soft rings.
// ---------------------------------------------------------------------------
#[derive(Debug)]
struct History<'a> {
    media: &'a PromoMedia,
}

impl Scene for History<'_> {
    fn duration(&self) -> Duration<'_> {
        Duration::Seconds(HISTORY_LEN)
    }

    fn name(&self) -> &'static str {
        "History"
    }

    fn overlap(&self) -> Overlap {
        Overlap::Previous(OVERLAP)
    }

    fn render_frame<'a>(&'a self, mut frame: Frame, ctx: &FFramesContext<'a, '_>) -> Svgr<'a> {
        let len = HISTORY_LEN + OVERLAP;
        let alpha = scene_alpha(&frame, len, false, false);

        let h1 = ["Bring back an", "earlier version."];
        let head_size = fit_lines(&mut frame, ctx, &h1, 92, TEXT_W, 600);
        let sub = ["Note history keeps earlier versions", "on this device. Restore any one."];
        let sub_size = fit_lines(&mut frame, ctx, &sub, 32, TEXT_W, 400);

        let z = 1.015 + 0.045 * val(&frame, 0.5, 0.0, 1.0, &DRIFT);
        let row_p = val(&frame, 1.05, 0.0, 1.0, &ENTER);
        let restore_p = val(&frame, 2.0, 0.0, 1.0, &ENTER);
        // Outlines measured against the rendered history card: the selected
        // version row and the Restore this version button, with padding.
        let row_x = APP_X + 273.0;
        let row_y = APP_Y + 192.0;
        let row_w = 224.0;
        let row_h = 61.0;
        let btn_x = APP_X + 534.0 / 900.0 * APP_W;
        let btn_y = APP_Y + 379.0 / 530.0 * APP_H;
        let btn_w = 121.0 / 900.0 * APP_W;
        let btn_h = 32.0 / 530.0 * APP_H;
        let rings = fframes::svgr!(
            <g>
                <rect x={row_x} y={row_y} width={row_w} height={row_h} rx="7" fill="none" stroke={APP_ROUTE} stroke-width="2.5" opacity={row_p * 0.85} />
                <rect x={btn_x} y={btn_y} width={btn_w} height={btn_h} rx="7" fill="none" stroke={APP_ROUTE} stroke-width="2.5" opacity={restore_p * 0.85} />
            </g>
        );

        let card = screenshot_card(
            self.media.note_history_png.href(),
            "history",
            z,
            0.42,
            0.48,
            vec![rings],
        );

        let (kick, rule) = kicker_and_rule(&frame, "03 · HISTORY", 0.14);
        let (t1a, t1y) = rise(&frame, 0.24, 18.0, &ENTER);
        let (t2a, t2y) = rise(&frame, 0.33, 18.0, &ENTER);
        let (sa, sy) = rise(&frame, 0.46, 14.0, &ENTER);

        // Earlier -> Restored chips under the subhead.
        let chip_a = val(&frame, 1.05, 0.0, 1.0, &ENTER);
        let arrow_p = val(&frame, 1.5, 0.0, 1.0, &ENTER);
        let chip_b = val(&frame, 2.1, 0.0, 1.0, &SPRING);
        let chip_y = 766.0;
        let arrow_w = 74.0 * arrow_p;
        let chips = fframes::svgr!(
            <g>
                <g opacity={chip_a} transform={Transform::translate(0, (1.0 - chip_a) * 12.0)}>
                    <rect x={MARGIN_X} y={chip_y} width="176" height="56" rx="8" fill={STAGE_CARD} stroke={STAGE_LINE} stroke-width="1.5" />
                    <text x={MARGIN_X + 88.0} y={chip_y + 37.0} text-anchor="middle" font-family={SANS} font-weight="500" font-size="28" fill={STAGE_SOFT}>"Earlier"</text>
                </g>
                <g opacity={arrow_p}>
                    <path d={format!("M{} {} H{}", MARGIN_X + 194.0, chip_y + 28.0, MARGIN_X + 194.0 + arrow_w)} stroke={STAGE_ACCENT} stroke-width="2.5" stroke-linecap="round" />
                    <path d={format!("M{} {} l-10 -8 v16 z", MARGIN_X + 194.0 + arrow_w, chip_y + 28.0)} fill={STAGE_ACCENT} />
                </g>
                <g opacity={chip_b} transform={Transform::translate(0, (1.0 - chip_b) * 10.0)}>
                    <rect x={MARGIN_X + 288.0} y={chip_y} width="190" height="56" rx="8" fill={STAGE_ACCENT} />
                    <text x={MARGIN_X + 383.0} y={chip_y + 37.0} text-anchor="middle" font-family={SANS} font-weight="600" font-size="28" fill={STAGE_BASE}>"Restored"</text>
                </g>
            </g>
        );

        fframes::svgr!(
            <g opacity={alpha}>
                {card}
                {kick}
                {rule}
                <g opacity={t1a} transform={Transform::translate(0, t1y)}>
                    <text x={MARGIN_X} y="510" font-family={SANS} font-weight="600" font-size={head_size} letter-spacing="-2.5" fill={APP_PAPER}>{h1[0]}</text>
                </g>
                <g opacity={t2a} transform={Transform::translate(0, t2y)}>
                    <text x={MARGIN_X} y={510.0 + head_size as f32 * 1.08} font-family={SANS} font-weight="600" font-size={head_size} letter-spacing="-2.5" fill={APP_PAPER}>{h1[1]}</text>
                </g>
                <g opacity={sa} transform={Transform::translate(0, sy)}>
                    <text x={MARGIN_X} y="644" font-family={SANS} font-weight="400" font-size={sub_size} fill={STAGE_SOFT}>{sub[0]}</text>
                    <text x={MARGIN_X} y="688" font-family={SANS} font-weight="400" font-size={sub_size} fill={STAGE_SOFT}>{sub[1]}</text>
                </g>
                {chips}
            </g>
        )
    }
}

// ---------------------------------------------------------------------------
// 5. Sync — real settings sync/E2EE screenshot, target list and lock card.
// ---------------------------------------------------------------------------
#[derive(Debug)]
struct Sync<'a> {
    media: &'a PromoMedia,
}

impl Scene for Sync<'_> {
    fn duration(&self) -> Duration<'_> {
        Duration::Seconds(SYNC_LEN)
    }

    fn name(&self) -> &'static str {
        "Sync"
    }

    fn overlap(&self) -> Overlap {
        Overlap::Previous(OVERLAP)
    }

    fn render_frame<'a>(&'a self, mut frame: Frame, ctx: &FFramesContext<'a, '_>) -> Svgr<'a> {
        let len = SYNC_LEN + OVERLAP;
        let alpha = scene_alpha(&frame, len, false, false);

        let h1 = ["Sync where", "you choose."];
        let head_size = fit_lines(&mut frame, ctx, &h1, 92, TEXT_W, 600);
        let sub = ["WebDAV, Nextcloud, Dropbox,", "S3, Joplin Server or a folder."];
        let sub_size = fit_lines(&mut frame, ctx, &sub, 32, TEXT_W, 400);

        let z = 1.015 + 0.045 * val(&frame, 0.45, 0.0, 1.0, &DRIFT);
        let ring_p = val(&frame, 1.1, 0.0, 1.0, &ENTER);
        // Master password (E2EE) block: label, field and helper text, padded.
        let ex = APP_X + 309.0;
        let ey = APP_Y + 296.0;
        let ew = 403.0;
        let eh = 91.0;
        let ring = fframes::svgr!(
            <rect x={ex} y={ey} width={ew} height={eh} rx="8" fill="none" stroke={APP_ROUTE} stroke-width="2.5" opacity={ring_p * 0.85} />
        );

        let card = screenshot_card(
            self.media.settings_sync_png.href(),
            "sync",
            z,
            0.42,
            0.45,
            vec![ring],
        );

        let (kick, rule) = kicker_and_rule(&frame, "04 · SYNC", 0.14);
        let (t1a, t1y) = rise(&frame, 0.24, 18.0, &ENTER);
        let (t2a, t2y) = rise(&frame, 0.33, 18.0, &ENTER);
        let (sa, sy) = rise(&frame, 0.46, 14.0, &ENTER);
        let lock_p = val(&frame, 1.1, 0.0, 1.0, &ENTER);

        let lock = fframes::svgr!(
            <g opacity={lock_p} transform={Transform::translate(0, (1.0 - lock_p) * 12.0)}>
                <rect x={MARGIN_X} y="740" width={TEXT_W as f32} height="82" rx="10" fill={STAGE_CARD} stroke={STAGE_LINE} stroke-width="1.5" />
                <g transform={Transform::translate(MARGIN_X + 28.0, 776.0)}>
                    <rect x="-9" y="-2" width="18" height="15" rx="3" fill="none" stroke={STAGE_ACCENT} stroke-width="2.2" />
                    <path d="M-5 -2 v-5 a5 5 0 0 1 10 0 v5" fill="none" stroke={STAGE_ACCENT} stroke-width="2.2" />
                    <circle cx="0" cy="5.5" r="2" fill={STAGE_ACCENT} />
                </g>
                <text x={MARGIN_X + 60.0} y="775" font-family={SANS} font-weight="600" font-size="28" fill={STAGE_ACCENT}>"End-to-end encryption"</text>
                <text x={MARGIN_X + 60.0} y="810" font-family={SANS} font-weight="400" font-size="28" fill={STAGE_SOFT}>"Master password stays here."</text>
            </g>
        );

        fframes::svgr!(
            <g opacity={alpha}>
                {card}
                {kick}
                {rule}
                <g opacity={t1a} transform={Transform::translate(0, t1y)}>
                    <text x={MARGIN_X} y="510" font-family={SANS} font-weight="600" font-size={head_size} letter-spacing="-2.5" fill={APP_PAPER}>{h1[0]}</text>
                </g>
                <g opacity={t2a} transform={Transform::translate(0, t2y)}>
                    <text x={MARGIN_X} y={510.0 + head_size as f32 * 1.08} font-family={SANS} font-weight="600" font-size={head_size} letter-spacing="-2.5" fill={APP_PAPER}>{h1[1]}</text>
                </g>
                <g opacity={sa} transform={Transform::translate(0, sy)}>
                    <text x={MARGIN_X} y="660" font-family={SANS} font-weight="400" font-size={sub_size} fill={STAGE_SOFT}>{sub[0]}</text>
                    <text x={MARGIN_X} y="704" font-family={SANS} font-weight="400" font-size={sub_size} fill={STAGE_SOFT}>{sub[1]}</text>
                </g>
                {lock}
            </g>
        )
    }
}

// ---------------------------------------------------------------------------
// 6. Appearance — light/dark settings screenshots with a soft wipe and chips.
// ---------------------------------------------------------------------------
#[derive(Debug)]
struct Appearance<'a> {
    media: &'a PromoMedia,
}

impl Scene for Appearance<'_> {
    fn duration(&self) -> Duration<'_> {
        Duration::Seconds(THEME_LEN)
    }

    fn name(&self) -> &'static str {
        "Appearance"
    }

    fn overlap(&self) -> Overlap {
        Overlap::Previous(OVERLAP)
    }

    fn render_frame<'a>(&'a self, mut frame: Frame, ctx: &FFramesContext<'a, '_>) -> Svgr<'a> {
        let len = THEME_LEN + OVERLAP;
        let alpha = scene_alpha(&frame, len, false, false);

        let headline = "Light or dark.";
        let head_size = fit_size(&mut frame, ctx, headline, 92, TEXT_W, 600);
        let sub = ["Warm paper by day.", "Deep forest at night."];
        let sub_size = fit_lines(&mut frame, ctx, &sub, 32, TEXT_W, 400);

        let wipe_start = 0.95;
        let w = val(&frame, wipe_start, 0.0, 1.0, &WIPE);
        let z = 1.015 + 0.02 * val(&frame, 0.35, 0.0, 1.0, &DRIFT);
        let cx = APP_X + APP_W * 0.5;
        let cy = APP_Y + APP_H * 0.5;
        let tx = cx * (1.0 - z);
        let ty = cy * (1.0 - z);
        let split_x = APP_X + APP_W * w;

        // Light card base, dark card clipped from the right as the wipe moves.
        let clip_id = "clip-theme";
        let shadow_id = "shadow-theme";
        let dark_clip = "clip-theme-dark";
        let card = fframes::svgr!(
            <g>
                <defs>
                    <clipPath id={clip_id}>
                        <rect x={APP_X} y={APP_Y} width={APP_W} height={APP_H} rx={APP_R} />
                    </clipPath>
                    <clipPath id={dark_clip}>
                        <rect x={APP_X} y={APP_Y} width={(APP_W * w).max(0.01)} height={APP_H} />
                    </clipPath>
                    <filter id={shadow_id} x="-20%" y="-20%" width="140%" height="150%">
                        <feGaussianBlur stdDeviation="24" />
                    </filter>
                </defs>
                <rect x={APP_X + 4.0} y={APP_Y + 22.0} width={APP_W - 8.0} height={APP_H} rx="24" fill="#050A07" opacity="0.55" filter={format!("url(#{shadow_id})")} />
                <g clip-path={format!("url(#{clip_id})")}>
                    <g transform={format!("translate({tx} {ty}) scale({z})")}>
                        <image href={self.media.settings_light_png.href()} x={APP_X} y={APP_Y} width={APP_W} height={APP_H} preserveAspectRatio="none" />
                    </g>
                    <g clip-path={format!("url(#{dark_clip})")}>
                        <g transform={format!("translate({tx} {ty}) scale({z})")}>
                            <image href={self.media.settings_dark_png.href()} x={APP_X} y={APP_Y} width={APP_W} height={APP_H} preserveAspectRatio="none" />
                        </g>
                    </g>
                    <g opacity={if w > 0.01 && w < 0.99 { 0.9 } else { 0.0 }}>
                        <rect x={split_x - 1.0} y={APP_Y} width="2" height={APP_H} fill={STAGE_ACCENT} />
                    </g>
                </g>
                <rect x={APP_X} y={APP_Y} width={APP_W} height={APP_H} rx={APP_R} fill="none" stroke={STAGE_LINE_STRONG} stroke-width="1.5" opacity="0.8" />
            </g>
        );

        let (kick, rule) = kicker_and_rule(&frame, "05 · APPEARANCE", 0.12);
        let (ta, ty) = rise(&frame, 0.22, 18.0, &ENTER);
        let (sa, sy) = rise(&frame, 0.36, 14.0, &ENTER);
        let chips_p = val(&frame, 0.55, 0.0, 1.0, &ENTER);
        let dark_active = w >= 0.5;

        let chip_y = 766.0;
        let chips = fframes::svgr!(
            <g opacity={chips_p} transform={Transform::translate(0, (1.0 - chips_p) * 12.0)}>
                <rect x={MARGIN_X} y={chip_y} width="164" height="56" rx="8" fill={APP_PAPER} stroke={if dark_active { STAGE_LINE } else { STAGE_ACCENT }} stroke-width="2" />
                <circle cx={MARGIN_X + 28.0} cy={chip_y + 28.0} r="5" fill={APP_ROUTE} opacity={if dark_active { 0.2 } else { 1.0 }} />
                <text x={MARGIN_X + 46.0} y={chip_y + 37.0} font-family={SANS} font-weight="600" font-size="28" fill={APP_INK}>"Light"</text>
                <rect x={MARGIN_X + 180.0} y={chip_y} width="164" height="56" rx="8" fill={STAGE_CARD} stroke={if dark_active { STAGE_ACCENT } else { STAGE_LINE }} stroke-width="2" />
                <circle cx={MARGIN_X + 208.0} cy={chip_y + 28.0} r="5" fill={STAGE_ACCENT} opacity={if dark_active { 1.0 } else { 0.25 }} />
                <text x={MARGIN_X + 226.0} y={chip_y + 37.0} font-family={SANS} font-weight="600" font-size="28" fill={STAGE_INK}>"Dark"</text>
            </g>
        );

        fframes::svgr!(
            <g opacity={alpha}>
                {card}
                {kick}
                {rule}
                <g opacity={ta} transform={Transform::translate(0, ty)}>
                    <text x={MARGIN_X} y="510" font-family={SANS} font-weight="600" font-size={head_size} letter-spacing="-2.5" fill={APP_PAPER}>{headline}</text>
                </g>
                <g opacity={sa} transform={Transform::translate(0, sy)}>
                    <text x={MARGIN_X} y="598" font-family={SANS} font-weight="400" font-size={sub_size} fill={STAGE_SOFT}>{sub[0]}</text>
                    <text x={MARGIN_X} y="642" font-family={SANS} font-weight="400" font-size={sub_size} fill={STAGE_SOFT}>{sub[1]}</text>
                </g>
                {chips}
            </g>
        )
    }
}

// ---------------------------------------------------------------------------
// 7. Closing — name and repository link, held clean.
// ---------------------------------------------------------------------------
#[derive(Debug)]
struct Closing;

impl Scene for Closing {
    fn duration(&self) -> Duration<'_> {
        Duration::Seconds(CLOSE_LEN)
    }

    fn name(&self) -> &'static str {
        "Closing"
    }

    fn overlap(&self) -> Overlap {
        Overlap::Previous(OVERLAP)
    }

    fn render_frame<'a>(&'a self, mut frame: Frame, ctx: &FFramesContext<'a, '_>) -> Svgr<'a> {
        let len = CLOSE_LEN + OVERLAP;
        let alpha = scene_alpha(&frame, len, false, true);

        let title_size = fit_size(&mut frame, ctx, "Joplin Lite", 128, 900, 600);
        let line = "A fast, local-first Markdown notebook.";
        let line_size = fit_size(&mut frame, ctx, line, 40, 900, 400);
        let url = "https://github.com/lsj5031/joplin-lite";
        let url_size = fit_size(&mut frame, ctx, url, 40, 1400, 500);
        let url_w = frame
            .text_width(ctx, FontQuery { family: MONO, size: url_size, weight: 500, ..Default::default() }, url)
            .unwrap_or(760) as f32;

        let (ta, ty) = rise(&frame, 0.18, 20.0, &SPRING);
        let (la, ly) = rise(&frame, 0.34, 16.0, &ENTER);
        let rule_p = val(&frame, 0.5, 0.0, 1.0, &ENTER);
        let url_p = val(&frame, 0.62, 0.0, 1.0, &ENTER);
        let (laba, laby) = rise(&frame, 0.52, 10.0, &ENTER);
        let rule_w = 120.0 * rule_p;
        let underline_w = url_w * url_p;

        fframes::svgr!(
            <g opacity={alpha}>
                <g opacity={ta} transform={Transform::translate(0, ty)}>
                    <text x={MARGIN_X} y="420" font-family={SANS} font-weight="600" font-size={title_size} letter-spacing="-3" fill={APP_PAPER}>"Joplin Lite"</text>
                </g>
                <g opacity={la} transform={Transform::translate(0, ly)}>
                    <text x={MARGIN_X} y="494" font-family={SANS} font-weight="400" font-size={line_size} fill={STAGE_INK}>{line}</text>
                </g>
                <rect x={MARGIN_X} y="540" width={ruler_w(rule_w)} height="2" rx="1" fill={STAGE_ACCENT} opacity="0.8" />
                <g opacity={laba} transform={Transform::translate(0, laby)}>
                    <text x={MARGIN_X} y="606" font-family={MONO} font-weight="600" font-size="28" letter-spacing="2.2" fill={STAGE_SOFT}>"SOURCE AND DOWNLOADS"</text>
                </g>
                <g opacity={url_p}>
                    <text x={MARGIN_X} y="672" font-family={MONO} font-weight="500" font-size={url_size} fill={STAGE_ACCENT}>{url}</text>
                    <rect x={MARGIN_X} y="690" width={ruler_w(underline_w)} height="1.5" rx="0.75" fill={STAGE_LINE_STRONG} />
                </g>
            </g>
        )
    }
}

// ---------------------------------------------------------------------------
// The video.
// ---------------------------------------------------------------------------
pub struct PromoVideo<'a> {
    media: &'a PromoMedia,
    opening: Opening<'a>,
    writing: Writing,
    finding: Finding<'a>,
    history: History<'a>,
    sync: Sync<'a>,
    appearance: Appearance<'a>,
    closing: Closing,
}

impl<'a> PromoVideo<'a> {
    pub fn new(media: &'a PromoMedia, _title: &'a str) -> Self {
        Self {
            media,
            opening: Opening { media },
            writing: Writing,
            finding: Finding { media },
            history: History { media },
            sync: Sync { media },
            appearance: Appearance { media },
            closing: Closing,
        }
    }
}

impl std::fmt::Debug for PromoVideo<'_> {
    fn fmt(&self, f: &mut std::fmt::Formatter<'_>) -> std::fmt::Result {
        f.debug_struct("PromoVideo").finish()
    }
}

impl Video for PromoVideo<'_> {
    const FPS: usize = FPS;
    const WIDTH: usize = WIDTH;
    const HEIGHT: usize = HEIGHT;
    const BACKGROUND_COLOR: Color = Color::hex(STAGE_BASE);

    fn duration(&self) -> Duration<'_> {
        Duration::Auto
    }

    fn audio(&self) -> AudioMap<'_> {
        AudioMap::none()
    }

    fn define_scenes(&self) -> Scenes<'_> {
        Scenes::from(vec![
            &self.opening as &dyn Scene,
            &self.writing as &dyn Scene,
            &self.finding as &dyn Scene,
            &self.history as &dyn Scene,
            &self.sync as &dyn Scene,
            &self.appearance as &dyn Scene,
            &self.closing as &dyn Scene,
        ])
    }

    fn render_frame<'a>(&'a self, frame: Frame, ctx: &FFramesContext<'a, '_>) -> Svgr<'a> {
        let _ = self.media;
        fframes::svgr!(
            <svg xmlns="http://www.w3.org/2000/svg" width={WIDTH} height={HEIGHT} viewBox="0 0 1920 1080">
                <defs>
                    <linearGradient id="stage-bg" x1="0" y1="0" x2="1" y2="1">
                        <stop offset="0" stop-color={STAGE_BASE} />
                        <stop offset="1" stop-color={STAGE_SUNKEN} />
                    </linearGradient>
                    <radialGradient id="stage-glow" cx="0.68" cy="0.48" r="0.62">
                        <stop offset="0" stop-color={STAGE_CARD} stop-opacity="0.8" />
                        <stop offset="1" stop-color={STAGE_CARD} stop-opacity="0" />
                    </radialGradient>
                </defs>
                <rect width="1920" height="1080" fill="url(#stage-bg)" />
                <rect width="1920" height="1080" fill="url(#stage-glow)" />
                {ctx.render_scenes(&frame)}
            </svg>
        )
    }
}
