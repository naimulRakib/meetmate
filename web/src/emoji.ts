import type { Key } from "./i18n";

/** The emoji panel, by group. Content only; the app's own icons are SVG. */
export const emoji: [Key, string[]][] = [
  ["emoji_faces", split("😀 😄 😁 😅 😂 🤣 😊 🙂 😉 😍 😘 😋 😜 🤪 😎 🤓 🥳 😏 😌 😴 🤤 🤗 🤭 🤫 🤔 😐 🙄 😬 😮 😲 🥺 😢 😭 😤 😡 🤯 😱 😳 🥶 🥵 😷 🤒 🤡 👻 💀")],
  ["emoji_hands", split("👍 👎 👌 ✌️ 🤞 🤟 🤙 👋 🙌 👏 🙏 💪 🤝 🫶 👀 🧠 🙈 🙉 🙊 🤷 🤦 💃 🕺")],
  ["emoji_hearts", split("❤️ 🧡 💛 💚 💙 💜 🖤 🤍 💔 💕 💯 ✨ 🔥 ⭐ 🎉 🎂 🎁 🌹 🌸 🌙 ☀️ 🌧️ 🌈")],
  ["emoji_campus", split("📚 📖 ✏️ 📝 🎓 🏫 💻 📱 🎧 🎵 🎬 🎮 ⚽ 🏏 🏸 ♟️ ☕ 🍵 🍛 🍟 🍕 🍜 🍦 🥭 🚌 🛺 🚲 🏖️ ⏰ 💤 🇧🇩")],
];

function split(s: string) { return s.split(" "); }

export const reactions = { love: "❤️", haha: "😂", wow: "😮", sad: "😢", angry: "😡", like: "👍" } as const;
export type Reaction = keyof typeof reactions;

const single = /^(?:\p{Extended_Pictographic}|\p{Emoji_Modifier}|\p{Regional_Indicator}|[\u200d\ufe0f\s])+$/u;

/** One to three emoji and nothing else are shown large. */
export function isBigEmoji(text: string) {
  return text.length < 40 && single.test(text) && (text.match(/\p{Extended_Pictographic}(?:\u200d\p{Extended_Pictographic}|[\ufe0f\u{1F3FB}-\u{1F3FF}])*|\p{Regional_Indicator}{2}/gu)?.length ?? 9) <= 3;
}
