// Fake data for the design step only. Removed when the backend is connected.
import type { Lang } from "./i18n";

export type Message = { id: number; mine: boolean; text: string; state?: "sending" | "sent" };

export const fakeChat: Record<Lang, Message[]> = {
  bn: [
    { id: 1, mine: false, text: "আমি বলব লাইব্রেরির পেছনের সিঁড়িটা। দুপুরে একদম চুপচাপ থাকে।" },
    { id: 2, mine: true, text: "বাহ! আমার পছন্দ টং দোকান। চা আর আড্ডা, আর কী লাগে।", state: "sent" },
    { id: 3, mine: false, text: "ঠিক 😄 তুমি কি রাত জাগা মানুষ?" },
    { id: 4, mine: true, text: "পরীক্ষার আগে তো অবশ্যই।", state: "sent" },
  ],
  en: [
    { id: 1, mine: false, text: "The stairs behind the library. So quiet at noon." },
    { id: 2, mine: true, text: "Nice! Mine is the tea stall. Cha and adda, what else do you need.", state: "sent" },
    { id: 3, mine: false, text: "True 😄 Are you a night owl?" },
    { id: 4, mine: true, text: "Before exams, definitely.", state: "sent" },
  ],
};

export const fakeReply: Record<Lang, string> = {
  bn: "হাহা, একই অবস্থা আমারও।",
  en: "Haha, same here.",
};
