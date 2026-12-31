// The rules, privacy policy and terms. Each sentence should match what the code
// does: change them together.
import type { Lang } from "./i18n";

export type Doc = { title: string; sections: { h: string; p: string[] }[] };

// DRAFT: needs lawyer review
export const rules: Record<Lang, Doc> = {
  bn: {
    title: "Community নিয়ম",
    sections: [
      { h: "সম্মান দিয়ে কথা বলো", p: ["অপরজনও তোমার মতো একজন student।", "হয়রানি, হুমকি, অশ্লীল কথা বা কাউকে ছোট করে কথা বলা যাবে না।"] },
      { h: "শুধু ১৮ বা তার বেশি", p: ["বয়স ১৮-র কম হলে MeetMate ব্যবহার করবে না।"] },
      { h: "নিজেকে নিরাপদ রাখো", p: ["নাম, phone number, ঠিকানা, টাকা, OTP বা PIN চেয়ো না, দিও না।", "Link, phone number আর টাকা বা OTP চাওয়ার message পাঠানো যায় না।", "অপরজন screenshot নিতে পারে, আমরা সেটা পুরোপুরি আটকাতে পারি না। এমন কিছু লিখো না যা ছড়ালে ক্ষতি হবে।"] },
      { h: "বিজ্ঞাপন বা bot না", p: ["কিছু বিক্রি বা প্রচার করতে এখানে এসো না।"] },
      { h: "খারাপ লাগলে", p: ["Next চাপো, বা Safety থেকে Block বা Report করো।", "নিয়ম ভাঙলে সতর্কতা, কিছুদিনের ban বা স্থায়ী ban হতে পারে।"] },
    ],
  },
  en: {
    title: "Community rules",
    sections: [
      { h: "Talk with respect", p: ["The other person is a student like you.", "No harassment, threats, sexual talk or putting people down."] },
      { h: "18 or older only", p: ["If you are under 18, don’t use MeetMate."] },
      { h: "Keep yourself safe", p: ["Don’t ask for or give names, phone numbers, addresses, money, an OTP or a PIN.", "Links, phone numbers and requests for money or an OTP can’t be sent.", "The other person can take a screenshot and we can’t fully stop that. Don’t write anything that would hurt you if it spread."] },
      { h: "No adverts or bots", p: ["Don’t come here to sell or promote anything."] },
      { h: "If something feels wrong", p: ["Press Next, or use Safety to block or report.", "Breaking the rules can mean a warning, a ban for some days or a permanent ban."] },
    ],
  },
};

// DRAFT: needs lawyer review
export const privacy: Record<Lang, Doc> = {
  bn: {
    title: "Privacy নীতি",
    sections: [
      { h: "যা রাখি", p: ["তোমার mail-এর ঠিকানা জমা রাখি না। ঠিকানা থেকে একটা গোপন key বানাই।", "ঠিকানায় + আর তার পরের অংশ বাদ যায়, তাই name+1@ আর name@ একই মানুষ।", "সাথে রাখি campus-এর domain (যেমন du.ac.bd), যাচাইয়ের মেয়াদ আর login cookie-র একটা ছাপ।", "Chat-এ কেউ তোমার mail দেখে না। Campus-এর নাম দেখে শুধু একই campus-এর কেউ, বা দুজনেই দেখাতে চাইলে। ছোট campus হলে তোমাকে চিনে ফেলা সহজ হতে পারে।", "IP address শুধু memory-তে গোনার জন্য। Database-এ লিখি না।"] },
      { h: "Chat", p: ["Message server-এর memory-তে থাকে, database বা log-এ না।", "শেষ ৫০টা message chat শেষ হওয়ার ২ মিনিট পর পর্যন্ত memory-তে থাকে, তারপর মুছে যায়।", "তুমি message তুলে নিলে অপরজনের কাছ থেকে সরে যায়, কিন্তু ওই সময় পর্যন্ত memory-তে থাকে। Report হলে আমাদের team সেটা দেখতে পারে।", "তুমি message দেখলে অপরজন “দেখেছে” লেখা দেখে।"] },
      { h: "Chat end-to-end encrypted না", p: ["Server তোমার message পড়তে পারে।", "একটা automatic filter link, phone number, গালি, টাকা বা OTP চাওয়া আর “আমার বয়স ১৮-র কম” ধরনের কথা খোঁজে।", "একই লেখা বারবার পাঠানো ধরতে লেখার একটা ছাপ শেষ লেখার পর প্রায় ১০ মিনিট memory-তে থাকে, লেখাটা না।"] },
      { h: "আবার কথা বলা", p: ["দুজনেই “আবার কথা বলব” চাপলে database-এ লিখি যে এই দুই গোপন key আবার কথা বলতে চায়, আর শেষ কবে কথা হয়েছে। Chat-এর কোনো লেখা না।", "একজন চাইলে অন্যজনকে জানাই না। তুমি তার জন্য অপেক্ষা করলে সে সেটা দেখে।", "৯০ দিন কথা না হলে, একজন সরালে, block করলে বা data মুছলে এটা মুছে যায়।"] },
      { h: "ছেলে, মেয়ে বা না বলা", p: ["তুমি চাইলে বলতে পারো তুমি ছেলে না মেয়ে, আর কার সাথে কথা বলতে চাও। আমরা যাচাই করি না।", "এটা তোমার phone-এ থাকে। খোঁজার সময় আর chat চলার সময় server-এর memory-তেও থাকে। Database, log বা report-এ যায় না।", "Camera check না করলে অপরজনকে দেখানো হয় না, তবে সে কাকে খুঁজছিল তা থেকে আন্দাজ করতে পারে।"] },
      { h: "Camera দিয়ে দেখা", p: ["পুরোটাই তোমার ইচ্ছা, আর তুমি চাপ না দিলে camera চালু হয় না।", "একটা ছোট model তোমার browser-এর ভেতরে চলে আর আন্দাজ করে তোমাকে ছেলে মনে হয় না মেয়ে। ছবি বা মুখের মাপ আমাদের বা কারো কাছে যায় না, জমাও থাকে না।", "তোমার কথার সাথে মিললে একটা টিক চালু হয়। তখন chat-এ অপরজন দেখে তুমি ছেলে না মেয়ে বলেছ। এই হ্যাঁ-না তোমার browser-এ থাকে, আর খোঁজা ও chat-এর সময় server-এর memory-তে। Database, log বা report-এ যায় না। টিক যেকোনো সময় সরানো যায়।", "আন্দাজ ভুল হতে পারে, কেউ ফাঁকিও দিতে পারে। তাই টিক মানে প্রমাণ না।"] },
      { h: "Report করলে", p: ["ওই chat-এর শেষ ৫০টা message, কারণ আর note database-এ যায়।", "একজন মানুষ সেটা পড়ে।", "৯০ দিন পর মুছে যায়।"] },
      { h: "Safety-র তথ্য", p: ["তোমার করা block তোমার data না মোছা পর্যন্ত থাকে।", "১৮-র কম বলা হলে শুধু ঘটনাটা রাখি, message না।", "সতর্কতা, ঘটনা আর শেষ হওয়া ban ১ বছর পর মুছে যায়। Appeal-এর লেখা ৯০ দিন পর।", "Admin যা করে তার log ১ বছর থাকে।"] },
      { h: "দৈনিক হিসাব", p: ["দিনে কতজন যাচাই করল, কত chat, কত report আর match হতে কত সময়, শুধু মোট সংখ্যা। কারো সাথে যুক্ত না।"] },
      { h: "তোমার browser-এ", p: ["ভাষা, আলো বা অন্ধকার, আর পছন্দ। Data মুছলে পছন্দও মুছে যায়।", "১৮০ দিনের একটা login cookie।", "App দ্রুত খোলার জন্য page-এর file, camera-র model-ও (ব্যবহার করলে)। Chat বা ছবি না।"] },
      { h: "বাইরে কাউকে", p: ["Code পাঠাতে একটা mail service ব্যবহার হয়, তখন ঠিকানাটা তাদের কাছে যায়।", "Server-টা একটা hosting company-র কাছ থেকে ভাড়া নেওয়া হতে পারে, দেশের বাইরেও। তখন আমরা যা রাখি তা তাদের computer-এ থাকে।", "এ ছাড়া chat বা report কোনো বাইরের service-এ পাঠাই না।"] },
      { h: "Backup", p: ["প্রতিদিন আর app update করার আগে database-এর একটা copy রাখা হয়। ৩০ দিন পর সেটা মুছে যায়।", "তাই মুছে ফেলা data backup-এ ৩০ দিন পর্যন্ত থেকে যেতে পারে।"] },
      { h: "Data মুছলে", p: ["তোমার যাচাই, login আর তোমার করা block সাথে সাথে মুছে যায়।", "গোপন key আর campus আরও ২ মিনিট থাকে, যাতে তোমার শেষ chat-এর অপরজন block বা report করতে পারে। মনে রাখার মতো কিছু না থাকলে তারপর মুছে যায়।", "অন্যরা তোমাকে যে block করেছে, আর তোমার আগের সতর্কতা, ban ও “বয়স ১৮-র কম” বলার ঘটনা (message না), ১ বছর পর্যন্ত থাকতে পারে, mail থেকে বানানো গোপন key আর campus-এর সাথে। সতর্কতা, এই ঘটনা আর শেষ হওয়া ban নিজের ১ বছরের সময় পার হলে আগেই মুছে যায়।", "একই mail দিয়ে আবার যাচাই করলে সেগুলো ফিরে আসে।", "Ban চললে ban শেষ না হওয়া পর্যন্ত key, campus, ban, appeal আর সংশ্লিষ্ট report থাকে (report সর্বোচ্চ ৯০ দিন)।", "তোমার নামে report দেখা বাকি থাকলে সেটা দেখা হওয়া বা ৯০ দিন পর্যন্ত থাকে।", "তুমি যে report করেছ সেটা থাকে, কিন্তু তোমার সাথে আর যুক্ত থাকে না।"] },
    ],
  },
  en: {
    title: "Privacy policy",
    sections: [
      { h: "What we keep", p: ["We don’t keep your mail address. We turn it into a secret key.", "Anything from a + in the address is ignored, so name+1@ and name@ are one person.", "With it we keep your campus domain (such as du.ac.bd), when your verification ends and a fingerprint of your login cookie.", "Nobody in a chat sees your mail. The name of your campus is shown only to someone from the same campus, or when you both choose to show it. On a small campus it can be easier to recognise you.", "Your IP address is only counted in memory. It is not written to the database."] },
      { h: "Chats", p: ["Messages stay in the server’s memory, not in the database or logs.", "The last 50 messages stay in memory until 2 minutes after the chat ends, then they are erased.", "A message you take back disappears for the other person but stays in memory until then. If the chat is reported, our team can see it.", "When you have seen a message, the other person sees “Seen”."] },
      { h: "Chats are not end-to-end encrypted", p: ["The server can read your messages.", "An automatic filter looks for links, phone numbers, abusive words, requests for money or an OTP, and statements such as “I am under 18”.", "To catch copied messages, a fingerprint of a text (not the text) stays in memory for about 10 minutes after you last wrote."] },
      { h: "Talking again", p: ["When both press “Talk again another day”, the database records that these two secret keys want to talk again, and when they last did. Nothing that was written in the chat.", "If only one asks, the other isn’t told. If you wait for them, they can see that.", "It is deleted after 90 days without a chat, or when one of you removes, blocks or deletes their data."] },
      { h: "Man, woman or not said", p: ["You can say if you are a man or a woman, and who you want to talk to. We don’t check it.", "It stays on your phone, and in the server’s memory while you search or chat. It never goes into the database, logs or reports.", "Without the camera check it is not shown to the other person, but they could guess it from who they searched for."] },
      { h: "The camera check", p: ["It is optional, and the camera never starts unless you tap.", "A small model runs inside your browser and guesses if you look like a man or a woman. No picture or face measurement is sent to us or anyone, or kept.", "If it matches what you said, a tick is turned on. The other person in a chat then sees if you said man or woman. This yes or no stays in your browser, and in the server’s memory while you search or chat. It never goes into the database, logs or reports. You can remove the tick any time.", "The guess can be wrong and it can be cheated, so a tick is not proof."] },
      { h: "If someone reports a chat", p: ["The last 50 messages of that chat, the reason and the note go into the database.", "A person reads them.", "They are deleted after 90 days."] },
      { h: "Safety records", p: ["Blocks you make stay until you delete your data.", "If someone says they are under 18, we record only that it happened, not the message.", "Warnings, events and finished bans are deleted after 1 year. Appeal text after 90 days.", "The log of admin actions is kept for 1 year."] },
      { h: "Daily totals", p: ["How many verified, how many chats and reports, and how long matching took. Only totals, linked to nobody."] },
      { h: "In your browser", p: ["Your language, light or dark, and preferences. Deleting your data also removes the preferences.", "A login cookie for 180 days.", "The page files, and the camera check’s model if you used it, so the app opens quickly. No chats or pictures."] },
      { h: "Who else sees it", p: ["A mail service sends the code, so it receives your address then.", "The server may be rented from a hosting company, also outside Bangladesh. What we keep is then stored on their computers.", "Apart from that, we send no chats or reports to any outside service."] },
      { h: "Backups", p: ["A copy of the database is made every day and before the app is updated. It is deleted after 30 days.", "So data you delete can remain in a backup for up to 30 days."] },
      { h: "When you delete your data", p: ["Your verification, logins and the blocks you made are removed at once.", "The secret key and your campus stay 2 more minutes, so the other person in your last chat can still block or report you. If there is nothing to remember, they are then deleted.", "Blocks others made against you, your past warnings and bans, and a record that you said you are under 18 (not the message), can be kept for 1 year with the secret key made from your mail and your campus. Warnings, these records and finished bans still go sooner when their own year is over.", "They come back if you verify the same mail again.", "If you are banned, the key, campus, ban, appeal and related reports stay until the ban ends (reports 90 days at most).", "If a report about you is waiting, it stays until it is reviewed or 90 days pass.", "Reports you made stay, but are no longer linked to you."] },
    ],
  },
};

// DRAFT: needs lawyer review
export const terms: Record<Lang, Doc> = {
  bn: {
    title: "ব্যবহারের শর্ত",
    sections: [
      { h: "কে ব্যবহার করতে পারে", p: ["১৮ বা তার বেশি বয়সী university student, নিজের ভার্সিটির mail দিয়ে।"] },
      { h: "তোমার দায়িত্ব", p: ["Community নিয়ম মেনে চলবে।", "তুমি যা লেখো তার দায় তোমার।", "অন্যের কথা সত্যি কি না আমরা যাচাই করি না।"] },
      { h: "আমরা যা করতে পারি", p: ["Report হওয়া chat পড়তে পারি।", "সতর্ক করতে বা ban করতে পারি। Ban নিয়ে একবার appeal করা যায়।", "তিনজন আলাদা মানুষ ২৪ ঘণ্টায় report করলে ২৪ ঘণ্টার জন্য chat নিজে থেকে বন্ধ হয়।"] },
      { h: "কোনো নিশ্চয়তা নেই", p: ["App যেমন আছে তেমন দেওয়া হচ্ছে, যেকোনো সময় বন্ধ থাকতে পারে।", "এটি কোনো বিশ্ববিদ্যালয়ের official app নয়।"] },
      { h: "বিপদে পড়লে", p: ["MeetMate জরুরি সেবা না। ৯৯৯-এ call করো।"] },
    ],
  },
  en: {
    title: "Terms of use",
    sections: [
      { h: "Who can use it", p: ["University students aged 18 or older, with their own university mail."] },
      { h: "Your part", p: ["Follow the community rules.", "You are responsible for what you write.", "We don’t check whether what others say is true."] },
      { h: "What we may do", p: ["We may read a reported chat.", "We may warn or ban. You can appeal a ban once.", "Three different people reporting someone within 24 hours stops their chat for 24 hours automatically."] },
      { h: "No guarantee", p: ["The app is offered as it is and may be unavailable at any time.", "This is not an official app of any university."] },
      { h: "In danger", p: ["MeetMate is not an emergency service. Call 999."] },
    ],
  },
};
