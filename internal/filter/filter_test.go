package filter

import (
	"os"
	"path/filepath"
	"testing"
	"time"
)

const starter = "../../config/filter"

func check(t *testing.T, f *Filter, want Level, texts ...string) {
	t.Helper()
	for _, s := range texts {
		if got := f.Check(s); got != want {
			t.Errorf("Check(%q) = %d, want %d", s, got, want)
		}
	}
}

func TestWords(t *testing.T) {
	f, err := Load(starter)
	if err != nil {
		t.Fatal(err)
	}
	check(t, f, Mild,
		// English, with the usual disguises
		"fuck", "FUCK off", "fuuuuck", "f u c k", "sh1t", "sh!t", "b!tch", "$hit", "a$$hole", "ｆｕｃｋ", "fu\u200bck", "what the shit!",
		// Banglish
		"tui ekta bokachoda", "Kuttar Baccha", "haramjada re", "khaaaanki",
		// Bangla
		"তুই একটা হারামজাদা", "কুত্তার  বাচ্চা।", "বা\u200cল", "খানকিিিি", "শুয়োরের বাচ্চা",
	)
	check(t, f, Severe,
		"I will kill you", "i'll kill you", "tore mere felbo", "তোকে মেরে ফেলব!", "send nudes", "motherfucker", "মালাউন",
	)
	// Ordinary words that contain or resemble listed ones.
	check(t, f, Clean,
		"Scunthorpe", "shitake mushroom", "dickens", "bitchumen", "assignment", "class", "bass guitar",
		"good book", "as usual", "magician", "magic", "I will kill time", "shift", "bokul",
		"বালক", "বালিশ", "বালতি", "সকাল বেলা", "মাগিফ", "মাগনা", "চুড়ি", "হারাম জিনিস খাই না", "কুকুরের বাচ্চা টা কিউট",
		"hi!", "wow!! 100", "price 450$", "room 101", "আমার roll ১২",
	)
}

func TestUnderage(t *testing.T) {
	f, err := Load(starter)
	if err != nil {
		t.Fatal(err)
	}
	check(t, f, Underage,
		"I am 17", "i'm 16.", "im 15 years old", "I’m only 14!", "my age is 17", "i am seventeen", "I'm in class 9",
		"amar boyos 17", "amar age 16", "ami 15 bochor er", "ami class nine e pori",
		"আমার বয়স ১৭", "আমার বয়স ১৬ বছর", "আমি ১৫ বছরের", "আমি ক্লাস নাইনে পড়ি", "আমি ক্লাস ১০ এ পড়ি",
		"hello, i am 17, you?", "i a\u200bm 16",
		// Ordinary words elsewhere in the message excuse nothing.
		"im 16, looking for friends", "I'm 16. when are you free?", "when are you free? im 16", "im sixteen for real",
		"i am 15 years old and i was bored", "it was fun, i am 16", "im 16 and you?",
		"amar boyos 16, dhaka theke", "ami 16 bochor, ctg theke bolchi", "age bolo, amar boyos 15",
		"আমার বয়স ১৬, ঢাকা থেকে বলছি", "আমি ১৫ বছর, তোমার আগে কেউ নেই", "আমার বয়স ১৭। তুমি যখন free হও বলো",
	)
	check(t, f, Clean,
		"I am 21", "i am 18", "I'm 17 minutes late", "i am 16 batch", "when I was 16", "I was 15 then",
		"my brother is 15 years old", "I have 12 books", "im 10/10 sure", "I'm in class right now",
		"ami 17 tarikh e ashbo", "amar boyos 22", "ami 15 bochor dhore dhakay", "amar boyos jokhon 16 chilo",
		"when i am 16 again", "when I'm 17, haha", "jokhon amar boyos 16 chilo", "amar boyos 16 chilo tokhon", "ami 16 bochor age eshechi",
		"ami 12 bochor theke dhakay", "যখন আমার বয়স ১৬ ছিল", "আমার বয়স ১৬ ছিল তখন", "আমি ১২ বছর আগে এসেছি", "আমি ১৩ বছর থেকে ঢাকায়",
		"i am 15 years ago person", "i am 16 km away",
		"আমার বয়স ২২", "আমার ভাইয়ের বয়স ১৫", "আমি ১৫ বছর ধরে ঢাকায়", "আমার বয়স যখন ১৬ ছিল", "আমি ১৭ তারিখে আসব", "আমি ১৭ ব্যাচ",
	)
}

func TestScam(t *testing.T) {
	f, err := Load(starter)
	if err != nil {
		t.Fatal(err)
	}
	check(t, f, Scam,
		"bkash e 500 taka pathao", "amake 200 taka dao", "Send me some money please", "bKash number dao", "500 taka bkash koro", "b\u200bkash e taka dao",
		"nagad a send money koro, please pathao", "OTP ta dao", "tell me the pin", "vul kore apnar number e taka gese, ferot den",
		"you have won a prize", "1xbet e kheli", "ghore boshe income koro",
		"বিকাশে ৫০০ টাকা পাঠাও", "আমাকে কিছু টাকা দাও", "তোমার বিকাশ নম্বর", "ওটিপি টা বলো", "ভুল করে টাকা চলে গেছে, ফেরত দেন",
	)
	check(t, f, Clean,
		"ami bkash e chakri kori", "শিশুর বিকাশ নিয়ে পড়ছি", "rocket science na", "ajke taka nai pocket e", "১০০ টাকার চা খেলাম",
		"pin drop silence", "bkash e taka tulle charge beshi", "we won the match", "income tax er class", "নগদ কিনলাম বইটা", "send me the notes", "roll number koto",
		"আমাকে বইটা দাও", "code run korche na",
	)
	for text, want := range map[string]bool{
		"ami bkash e chakri kori": true, "fb id dao": true, "whatsapp number ta dao": true, "তোমার ঠিকানা দাও": true,
		"facebook boring lage": false, "kemon acho": false, "আজ class ছিল": false,
	} {
		if f.Caution(text) != want {
			t.Errorf("Caution(%q) = %v", text, !want)
		}
	}
}

func TestMoreGaali(t *testing.T) {
	f, err := Load(starter)
	if err != nil {
		t.Fatal(err)
	}
	check(t, f, Mild, "khankir pola", "গান্ডু একটা", "ch0da", "হারামির বাচ্চা", "tor mare")
	check(t, f, Severe, "ছবি ভাইরাল করে দিব", "toke khun korbo", "nude pathao")
	check(t, f, Clean, "vodafone", "ধন সম্পদ", "cocktail", "হারানো দিন", "chodmobeshi na", "peacock")
}

func BenchmarkCheck(b *testing.B) {
	f, err := Load(starter)
	if err != nil {
		b.Fatal(err)
	}
	for b.Loop() {
		text := "ajke class e onek moja holo, tumi ki korcho? আজ ক্যাম্পাসে অনেক ভিড় ছিল"
		f.Check(text)
		f.Caution(text)
	}
}

func TestReload(t *testing.T) {
	dir := t.TempDir()
	write := func(name, text string, at time.Time) {
		p := filepath.Join(dir, name)
		if err := os.WriteFile(p, []byte(text), 0o600); err != nil {
			t.Fatal(err)
		}
		os.Chtimes(p, at, at)
	}
	now := time.Now()
	for _, name := range files {
		write(name, "", now)
	}
	f, err := Load(dir)
	if err != nil {
		t.Fatal(err)
	}
	check(t, f, Clean, "banana")
	write("mild.txt", "banana\n", now.Add(time.Second))
	if changed, err := f.Reload(); !changed || err != nil {
		t.Fatal(changed, err)
	}
	check(t, f, Mild, "a banana!")
	// A broken file keeps the lists that work.
	write("underage.txt", "([", now.Add(2*time.Second))
	if _, err := f.Reload(); err == nil {
		t.Fatal("bad pattern accepted")
	}
	check(t, f, Mild, "banana")
	if _, err := Load(t.TempDir()); err == nil {
		t.Fatal("missing lists accepted")
	}
}
