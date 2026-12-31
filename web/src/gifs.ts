// Animations that ship with the page, so no outside service learns who chats.
// Google's Noto Emoji Animation, CC BY 4.0, see public/CREDITS.txt.
const moving = import.meta.glob<string>("./gifs/*.gif", { eager: true, query: "?url", import: "default" });
const still = import.meta.glob<string>("./gifs/*.png", { eager: true, query: "?url", import: "default" });

const names = {
  bn: ["হাসি", "কান্না", "ভালোবাসা", "মুগ্ধ", "দারুণ", "হাই", "অভিনন্দন", "পার্টি", "স্টাইল", "ভাবছি", "অবাক", "ভয়", "মাথা নষ্ট", "রাগ", "ধুর", "প্লিজ", "ঘুম", "জড়িয়ে ধরা", "ধন্যবাদ", "হাততালি", "আগুন", "একশোতে একশো", "চা", "শেষ"],
  en: ["Laughing", "Crying", "Love", "Smitten", "Great", "Hi", "Congrats", "Party", "Cool", "Thinking", "Surprised", "Scared", "Mind blown", "Angry", "Whatever", "Please", "Sleepy", "Hug", "Thanks", "Clapping", "Fire", "Hundred", "Tea", "Dead"],
};

export const gifCount = names.en.length;
export const gifName = (lang: "bn" | "en", n: number) => names[lang][n - 1] ?? "GIF";
const file = (n: number, ext: string) => `./gifs/${String(n).padStart(2, "0")}.${ext}`;
export const gifUrl = (n: number) => moving[file(n, "gif")];
export const stillUrl = (n: number) => still[file(n, "png")];
