export type Lang = "bn" | "en";

const bn = {
  motto: "নাম নেই, ক্যাম্পাস আছে।",
  homeLine: "ভার্সিটির mail দিয়ে একবার যাচাই। তারপর শুধু আড্ডা।",
  start: "Chat শুরু করুন",
  online: "{n} জন এখন online",
  notOfficial: "এটি কোনো বিশ্ববিদ্যালয়ের official app নয়।",
  settings: "Settings",
  switchLang: "English",
  switchLangLabel: "Switch to English",

  cardName: "নাম",
  cardCampus: "ক্যাম্পাস",
  cardVerified: "আছে",
  stamp: "যাচাই",
  cardMine: "তোমার card, নাম ছাড়া",
  cardTheirs: "অপরজনের card, নাম ছাড়া",

  searching: "একজনকে খুঁজছি",
  searchingHint: "পেলেই chat খুলে যাবে। এই page খোলা রাখো।",
  elapsed: "{t} ধরে খুঁজছি",
  cancel: "বাতিল করো",
  nobody: "এখন কেউ নেই। সব campus-\u2060এ খুঁজব?",
  widen: "সব campus-\u2060এ খোঁজো",
  keepWaiting: "না হলে তোমার campus-\u2060এই খুঁজতে থাকব।",
  found: "পেয়ে গেছি!",

  chatTitle: "Verified Campus",
  icebreakerLead: "গল্প শুরু করতে পারো এভাবে",
  icebreaker: "ক্যাম্পাসে তোমার সবচেয়ে প্রিয় জায়গা কোনটা, আর কেন?",
  messages: "Message তালিকা",
  you: "তুমি",
  them: "অপরজন",
  typing: "অপরজন লিখছে…",
  sending: "পাঠানো হচ্ছে",
  sent: "পাঠানো হয়েছে",
  placeholder: "কিছু লেখো…",
  inputLabel: "তোমার message",
  send: "পাঠাও",
  next: "Next",
  nextLabel: "এই chat শেষ করে নতুন কাউকে খোঁজো",
  ending: "{n} সেকেন্ডে chat শেষ হবে",
  undo: "ফিরে যাও",
  left: "অপরজন চলে গেছে",
  leftHint: "চাইলে এখনই নতুন কারো সাথে কথা বলো।",
  findNew: "নতুন কাউকে খুঁজি",
  home: "Home-এ ফিরে যাও",
  blocked: "Link আর phone number পাঠানো যায় না। ওটা বাদ দিয়ে আবার পাঠাও।",
};

export type Key = keyof typeof bn;

const en: Record<Key, string> = {
  motto: "No name. Just campus.",
  homeLine: "Verify once with your university mail. After that, just talk.",
  start: "Start chatting",
  online: "{n} online now",
  notOfficial: "This is not an official app of any university.",
  settings: "Settings",
  switchLang: "বাংলা",
  switchLangLabel: "বাংলায় দেখো",

  cardName: "Name",
  cardCampus: "Campus",
  cardVerified: "Verified",
  stamp: "Verified",
  cardMine: "Your card, with no name",
  cardTheirs: "Their card, with no name",

  searching: "Looking for someone",
  searchingHint: "The chat opens as soon as we find them. Keep this page open.",
  elapsed: "Looking for {t}",
  cancel: "Cancel",
  nobody: "No one is here right now. Search all campuses?",
  widen: "Search all campuses",
  keepWaiting: "If not, we’ll keep looking on your campus.",
  found: "Found someone!",

  chatTitle: "Verified Campus",
  icebreakerLead: "You could start with this",
  icebreaker: "What’s your favourite spot on campus, and why?",
  messages: "Messages",
  you: "You",
  them: "Them",
  typing: "They’re typing…",
  sending: "Sending",
  sent: "Sent",
  placeholder: "Write something…",
  inputLabel: "Your message",
  send: "Send",
  next: "Next",
  nextLabel: "End this chat and find someone new",
  ending: "Chat ends in {n} s",
  undo: "Go back",
  left: "They have left",
  leftHint: "You can talk to someone new right away.",
  findNew: "Find someone new",
  home: "Back to Home",
  blocked: "Links and phone numbers can’t be sent. Remove it and send again.",
};

const dict = { bn, en };

/** Digits follow the language: ০-৯ in Bangla. */
export function num(lang: Lang, value: number | string): string {
  const s = String(value);
  return lang === "bn" ? s.replace(/[0-9]/g, (d) => "০১২৩৪৫৬৭৮৯"[+d]) : s;
}

export function translator(lang: Lang) {
  return (key: Key, vars: Record<string, string | number> = {}) =>
    dict[lang][key].replace(/\{(\w+)\}/g, (_, name) => num(lang, vars[name] ?? ""));
}

export type T = ReturnType<typeof translator>;
