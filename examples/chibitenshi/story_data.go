// Copyright 2026 Daniela Petruzalek
//
// Licensed under the Apache License, Version 2.0 (the "License");
// you may not use this file except in compliance with the License.
// You may obtain a copy of the License at
//
//     http://www.apache.org/licenses/LICENSE-2.0
//
// Unless required by applicable law or agreed to in writing, software
// distributed under the License is distributed on an "AS IS" BASIS,
// WITHOUT WARRANTIES OR CONDITIONS OF ANY KIND, either express or implied.
// See the License for the specific language governing permissions and
// limitations under the License.

package main

// ROM-resident story scripts, speaker names, chapter headers, biome selectors,
// Mega Drive credits roll, and Paprika dedication/awareness pages.
// Every dialogue line is strictly <= 29 chars, every header/credits/awareness
// line is strictly <= 32 chars, and every byte is uppercase ASCII 32..90.

// Standalone scenic cutscene headers (in-stage banter IDs never enter modeCutscene).
//
//chibiten:rodata
var cutsceneHeaders = [12]string{
	cutIntro:     "PROLOGUE: THE SILENT SKY",
	cutS1Clear:   "STAGE 1: SUNLIT SKY MEADOW",
	cutS2Clear:   "STAGE 2: HONEYCOMB WINDMILLS",
	cutS3Clear:   "STAGE 3: LANTERN CLOUD HARBOR",
	cutS4Clear:   "STAGE 4: CRYSTAL AURORA CAVERNS",
	cutEnding:    "EPILOGUE: AETHER SANCTUARY",
	cutSecret100: "PERFECT STAR TREAT MASTER!",
}

//chibiten:rodata
var speakerNames = [8]string{
	speakerNarrator:    "",
	speakerPaprika:     "PAPRIKA",
	speakerShoyu:       "SHOYU",
	speakerSophie:      "SOPHIE",
	speakerGrumblepuff: "KING GRUMBLEPUFF",
	speakerTicktock:    "CAPTAIN TICKTOCK",
	speakerNemu:        "COUNT NEMU",
	speakerHoneybell:   "QUEEN HONEYBELL",
}

//chibiten:rodata
var cutsceneBiomes = [12]uint8{
	cutIntro:     0,
	cutS1Clear:   0,
	cutS2Clear:   1,
	cutS3Clear:   2,
	cutS4Clear:   3,
	cutEnding:    0,
	cutSecret100: 0,
}

//chibiten:rodata
var cutIntroBoxes = [4]cutsceneBox{
	{
		speaker: speakerNarrator,
		line1:   "HIGH ABOVE THE CLOUDS SHINES",
		line2:   "THE AETHER SANCTUARY, HOME OF",
		line3:   "FIVE MAGICAL STAR CHIMES.",
	},
	{
		speaker: speakerNemu,
		line1:   "HOOT... TOO MUCH PLAYTIME!",
		line2:   "I CLAIM ALL FIVE STAR CHIMES",
		line3:   "FOR ETERNAL NO-PLAY NAPTIME!",
	},
	{
		speaker: speakerShoyu,
		line1:   "MRROW! HANG ON, SOPHIE!",
		line2:   "THE WIND SPLIT US UP! I AM",
		line3:   "NEAR SKY MEADOW! HELP!",
	},
	{
		speaker: speakerPaprika,
		line1:   "NO-PLAY NAPTIME? NO WAY!",
		line2:   "I WILL FIND SHOYU AND SOPHIE",
		line3:   "AND RING ALL FIVE CHIMES!",
	},
}

//chibiten:rodata
var cutS1PreBossBoxes = [4]cutsceneBox{
	{
		speaker: speakerShoyu,
		line1:   "MRROW! PAPRIKA, YOU MADE IT!",
		line2:   "THE WIND BLEW SOPHIE PAST THE",
		line3:   "WINDMILLS TOWARD THE HARBOR!",
	},
	{
		speaker: speakerShoyu,
		line1:   "THE MEADOW CHIME IS RIGHT",
		line2:   "AHEAD! I WILL CHEER YOU ON",
		line3:   "AGAINST THAT SOGGY BULLY!",
	},
	{
		speaker: speakerGrumblepuff,
		line1:   "GRUMBLE! QUIET, TINY KITTENS!",
		line2:   "COUNT NEMU GAVE ME THIS SHINY",
		line3:   "BELL FOR MY NAP! POOF OFF!",
	},
	{
		speaker: speakerPaprika,
		line1:   "NYAA! NO HOGGING STAR CHIMES!",
		line2:   "TIME TO BONK SOME SUNSHINE",
		line3:   "INTO THIS GRUMPY CLOUD!",
	},
}

//chibiten:rodata
var cutS1ClearBoxes = [3]cutsceneBox{
	{
		speaker: speakerPaprika,
		line1:   "WHEEE! THE MEADOW STAR CHIME",
		line2:   "IS SINGING AGAIN! ONE DOWN,",
		line3:   "FOUR MORE CHIMES TO GO!",
	},
	{
		speaker: speakerShoyu,
		line1:   "MRROW! I WILL GUARD THE",
		line2:   "MEADOW CHIME HERE SO NEMU",
		line3:   "CANNOT SNATCH IT BACK!",
	},
	{
		speaker: speakerPaprika,
		line1:   "GOOD PLAN, SHOYU! I WILL FLY",
		line2:   "TO HONEYCOMB WINDMILLS NEXT",
		line3:   "AND FIND THE AMBER CHIME!",
	},
}

//chibiten:rodata
var cutS2PreBossBoxes = [4]cutsceneBox{
	{
		speaker: speakerHoneybell,
		line1:   "BZZT! WELCOME, LITTLE ANGEL!",
		line2:   "I AM QUEEN HONEYBELL, RULER",
		line3:   "OF THE HONEYCOMB WINDMILLS!",
	},
	{
		speaker: speakerPaprika,
		line1:   "NYAA! YOUR MAJESTY, MAY I",
		line2:   "PLEASE RING THE AMBER CHIME?",
		line3:   "COUNT NEMU SILENCED THE SKY!",
	},
	{
		speaker: speakerHoneybell,
		line1:   "BZZ-HAHA! COUNT NEMU SAID A",
		line2:   "BRAVE KITTEN WOULD DROP BY!",
		line3:   "CARE FOR A ROYAL HONEY DUEL?",
	},
	{
		speaker: speakerPaprika,
		line1:   "A SWEET SKY DUEL? YOU BET!",
		line2:   "READY OR NOT, YOUR MAJESTY,",
		line3:   "HERE COMES MY ANGEL HALO!",
	},
}

//chibiten:rodata
var cutS2ClearBoxes = [3]cutsceneBox{
	{
		speaker: speakerHoneybell,
		line1:   "BZZT! SPLENDID FLYING, DEAR!",
		line2:   "THE AMBER STAR CHIME WOKE UP",
		line3:   "EVERY WINDMILL IN THE SKY!",
	},
	{
		speaker: speakerHoneybell,
		line1:   "MY SCOUT BEES SPOTTED YOUR",
		line2:   "STARRY-EYED FRIEND SOPHIE",
		line3:   "AT LANTERN CLOUD HARBOR!",
	},
	{
		speaker: speakerPaprika,
		line1:   "REALLY?! THANK YOU, QUEEN!",
		line2:   "HANG TIGHT, SOPHIE! I AM",
		line3:   "FLYING TO THE HARBOR NOW!",
	},
}

//chibiten:rodata
var cutS3PreBossBoxes = [4]cutsceneBox{
	{
		speaker: speakerSophie,
		line1:   "MEW... PAPRIKA! YOU FOUND ME!",
		line2:   "THE LANTERN CHIME IS HERE,",
		line3:   "BUT THAT WIND-UP OWL GUARD...",
	},
	{
		speaker: speakerTicktock,
		line1:   "TICK-TOCK! HALT, TRESPASSERS!",
		line2:   "HARBOR CURFEW BEGAN AT EIGHT!",
		line3:   "ALL CATS TO BED RIGHT NOW!",
	},
	{
		speaker: speakerSophie,
		line1:   "MEW! CATS NEVER OBEY CURFEW!",
		line2:   "ESPECIALLY FROM A WIND-UP",
		line3:   "TEACUP OWL! YOU GOT THIS!",
	},
	{
		speaker: speakerPaprika,
		line1:   "SORRY, CAPTAIN CLOCKWORK!",
		line2:   "OUR SCHEDULE SAYS IT IS TIME",
		line3:   "TO RING THE LANTERN CHIME!",
	},
}

//chibiten:rodata
var cutS3ClearBoxes = [3]cutsceneBox{
	{
		speaker: speakerTicktock,
		line1:   "BZZT... SPRING UNWOUND...",
		line2:   "CURFEW CANCELED... HAVE A",
		line3:   "PUNCTUAL EVENING, ANGELS...",
	},
	{
		speaker: speakerSophie,
		line1:   "MEW... THE HARBOR LANTERNS",
		line2:   "GLOW BRIGHT AGAIN! I WILL",
		line3:   "GUARD THIS CHIME FOR YOU!",
	},
	{
		speaker: speakerPaprika,
		line1:   "THREE CHIMES SAVED! ONLY TWO",
		line2:   "LEFT! NEXT STOP: CRYSTAL",
		line3:   "AURORA CAVERNS! LET'S FLY!",
	},
}

//chibiten:rodata
var cutS4ClearBoxes = [3]cutsceneBox{
	{
		speaker: speakerNarrator,
		line1:   "THE CRYSTAL CHIME RESONATES!",
		line2:   "AURORA RIBBONS WEAVE A BRIDGE",
		line3:   "OF STARLIGHT ACROSS THE SKY!",
	},
	{
		speaker: speakerPaprika,
		line1:   "FOUR CHIMES RINGING! THERE",
		line2:   "IS COUNT NEMU'S STARLIT",
		line3:   "CLOCKTOWER RIGHT AHEAD!",
	},
	{
		speaker: speakerPaprika,
		line1:   "SHOYU AND SOPHIE WILL MEET ME",
		line2:   "AT THE SUMMIT! ONE BIG OWL",
		line3:   "LEFT TO WAKE UP! HERE I GO!",
	},
}

//chibiten:rodata
var cutS5PreBossBoxes = [4]cutsceneBox{
	{
		speaker: speakerShoyu,
		line1:   "MRROW! WE MADE IT, PAPRIKA!",
		line2:   "MEADOW AND HARBOR ARE SAFE.",
		line3:   "SOPHIE AND I HAVE YOUR BACK!",
	},
	{
		speaker: speakerNemu,
		line1:   "YAAAWN... HOOT! THREE CATS?!",
		line2:   "DO YOU KNOW HOW HARD IT IS",
		line3:   "TO NAP WITH CHIMES RINGING?",
	},
	{
		speaker: speakerNemu,
		line1:   "BEHOLD THE CROWN STAR CHIME!",
		line2:   "AS LORD OF NAPTIME, I RULE",
		line3:   "THIS SKY SILENT FOREVER! ZZZ!",
	},
	{
		speaker: speakerPaprika,
		line1:   "NYAA! NAPS ARE NICE, NEMU,",
		line2:   "BUT FRIENDS AND PLAYTIME MAKE",
		line3:   "THE SKY SHINE! GIVE IT BACK!",
	},
}

//chibiten:rodata
var cutS5Phase3Boxes = [2]cutsceneBox{
	{
		speaker: speakerNemu,
		line1:   "WHOA-HOOT! MY NIGHTCAP!",
		line2:   "MY GOLDEN POM-POM HOLDS ALL",
		line3:   "MY NAP MAGIC! FULL POWER!",
	},
	{
		speaker: speakerShoyu,
		line1:   "MRROW! HIS GOLDEN NIGHTCAP",
		line2:   "IS SLIPPING! GIVE HIM ONE",
		line3:   "BIG BONK, PAPRIKA!",
	},
}

//chibiten:rodata
var cutS5DefeatBoxes = [3]cutsceneBox{
	{
		speaker: speakerNemu,
		line1:   "HOOT?! MY NIGHTCAP... AWAKE!",
		line2:   "OH MY FEATHERS... I WAS SO",
		line3:   "CRANKY WITHOUT MY COZY NAP!",
	},
	{
		speaker: speakerNemu,
		line1:   "FORGIVE THIS SILLY OLD OWL.",
		line2:   "HERE IS THE CROWN STAR CHIME.",
		line3:   "MAYBE PLAYTIME IS FUN TOO...",
	},
	{
		speaker: speakerPaprika,
		line1:   "NYAA! WE FORGIVE YOU, NEMU!",
		line2:   "COME TO AETHER SANCTUARY FOR",
		line3:   "STAR TREATS AND SUNBEAMS!",
	},
}

//chibiten:rodata
var cutEndingBoxes = [4]cutsceneBox{
	{
		speaker: speakerNarrator,
		line1:   "ALL FIVE STAR CHIMES RING OUT",
		line2:   "ACROSS THE AETHER SANCTUARY!",
		line3:   "WARM SUNSHINE FILLS THE SKY.",
	},
	{
		speaker: speakerSophie,
		line1:   "MEW... THE CHIMES SOUND SO",
		line2:   "SWEET! SHOYU AND I SET OUT",
		line3:   "STAR TREATS FOR EVERYONE!",
	},
	{
		speaker: speakerNemu,
		line1:   "HOOT! THESE STAR TREATS ARE",
		line2:   "SPLENDID! PLAY FIRST, THEN",
		line3:   "NAP IN A SUNBEAM... ZZZ!",
	},
	{
		speaker: speakerPaprika,
		line1:   "WHEEE! BEST SKY PICNIC EVER!",
		line2:   "THANK YOU FOR FLYING WITH US!",
		line3:   "SEE YOU NEXT PLAYTIME!",
	},
}

//chibiten:rodata
var cutSecret100Boxes = [2]cutsceneBox{
	{
		speaker: speakerPaprika,
		line1:   "NYAA! YOU FOUND EVERY SINGLE",
		line2:   "STAR TREAT IN ALL FIVE SKIES!",
		line3:   "YOU ARE A TRUE SKY ANGEL!",
	},
	{
		speaker: speakerNemu,
		line1:   "HOOT! EVEN MY SECRET MIDNIGHT",
		line2:   "SNACK STASH?! WELL PLAYED!",
		line3:   "SWEET DREAMS, STAR CHAMPION!",
	},
}

//chibiten:rodata
var npcDialogueBoxes = [10]cutsceneBox{
	{
		speaker: speakerShoyu,
		line1:   "MRROW! +2 HEARTS FOR YOU!",
		line2:   "TIP: SWAP TO PURE CAT WITH C",
		line3:   "AND CLAW SHELLS WITH B!",
	},
	{
		speaker: speakerSophie,
		line1:   "MEW... +2 HEARTS, PAPRIKA!",
		line2:   "THE MEADOW CHIME ONCE KEPT",
		line3:   "THESE FIELDS WARM AND SUNNY!",
	},
	{
		speaker: speakerShoyu,
		line1:   "MRROW! FRESH PAPER BALL +3!",
		line2:   "TIP: RIDE WINDMILL UPDRAFTS",
		line3:   "AND FLUTTER GLIDE HIGH!",
	},
	{
		speaker: speakerSophie,
		line1:   "MEW... +2 HEARTS! STAY SHARP!",
		line2:   "TIP: THROW YOUR HALO TO HIT",
		line3:   "BELLS AND SNAG STAR TREATS!",
	},
	{
		speaker: speakerShoyu,
		line1:   "MRROW! +2 HEARTS! GO GET EM!",
		line2:   "TIP: STAY QUICK ON YOUR PAWS",
		line3:   "WHEN CROSSING HARBOR DECKS!",
	},
	{
		speaker: speakerSophie,
		line1:   "MEW... +2 HEARTS! BE BRAVE!",
		line2:   "TICKTOCK'S SHIELD BLOCKS:",
		line3:   "STRIKE BEHIND OR REFLECT!",
	},
	{
		speaker: speakerShoyu,
		line1:   "MRROW! FRESH PAPER BALL +3!",
		line2:   "SECRET TIP: USE PURE CAT IN",
		line3:   "THE LOWER CRYSTAL TUNNEL!",
	},
	{
		speaker: speakerSophie,
		line1:   "MEW... +2 HEARTS! SHINE ON!",
		line2:   "TIP: REFLECT DREAM-ORBS BACK",
		line3:   "WITH YOUR GOLDEN HALO!",
	},
	{
		speaker: speakerShoyu,
		line1:   "MRROW! +2 HEARTS FOR NEMU!",
		line2:   "COUNT NEMU IS JUST UP AHEAD!",
		line3:   "GO RING THAT CROWN CHIME!",
	},
	{
		speaker: speakerSophie,
		line1:   "MEW... FULL HEARTS BLESSING!",
		line2:   "WE BELIEVE IN YOU, PAPRIKA!",
		line3:   "SHINE BRIGHT IN THE FINALE!",
	},
}

//chibiten:rodata
var creditsLines = [37]string{
	"CHIBI TENSHI",
	"THE FIVE STAR CHIMES",
	"",
	"- GAME CAST -",
	"PAPRIKA - THE CHIBI TENSHI",
	"SHOYU - AMBER-EYED PAL",
	"SOPHIE - STARRY-EYED PAL",
	"KING GRUMBLEPUFF",
	"QUEEN HONEYBELL",
	"CAPTAIN TICKTOCK",
	"COUNT NEMU, LORD OF NAPTIME",
	"",
	"- PRODUCTION STAFF -",
	"CREATED AND DIRECTED BY",
	"DANIELA PETRUZALEK",
	"",
	"ENGINE AND 68K TOOLCHAIN",
	"CHIBITEN ENGINE",
	"",
	"GAME AND LEVEL DESIGN",
	"CHIBI TENSHI DESIGN TEAM",
	"",
	"16-BIT PIXEL ARTWORK",
	"CHIBI TENSHI ART TEAM",
	"",
	"FM AND PSG SOUNDTRACK",
	"CHIBI TENSHI AUDIO TEAM",
	"",
	"SPECIAL THANKS TO",
	"SHOYU, SOPHIE, AND",
	"EVERY COZY VOID CAT",
	"",
	"(C) 2026 DANIELA PETRUZALEK",
	"BUILT FOR SEGA MEGA DRIVE",
	"POWERED BY CHIBITEN GO",
	"",
	"THE END!",
}

//chibiten:rodata
var awarenessPage0Lines = [12]string{
	"IN LOVING MEMORY OF PAPRIKA",
	"",
	"DEDICATED TO PAPRIKA, THE REAL",
	"LITTLE ANGEL CAT WHO INSPIRED",
	"CHIBI TENSHI.",
	"",
	"SHE PASSED AWAY FROM FELINE",
	"LOW-GRADE LYMPHOMA, LEAVING",
	"HER SWEET SPIRIT IN EVERY SKY",
	"AND STAR CHIME OF THIS WORLD.",
	"",
	"FOREVER LOVED, NEVER FORGOTTEN.",
}

//chibiten:rodata
var awarenessPage1Lines = [12]string{
	"FELINE LOW-GRADE LYMPHOMA",
	"(SMALL-CELL LYMPHOMA IN CATS)",
	"",
	"WATCH FOR EARLY SIGNS:",
	"- GRADUAL WEIGHT LOSS",
	"- CHRONIC VOMITING OR DIARRHEA",
	"- APPETITE OR ENERGY CHANGES",
	"",
	"ASK YOUR VET ABOUT CHECKUPS AND",
	"ABDOMINAL ULTRASOUND. CAUGHT",
	"EARLY, THIS TREATABLE CONDITION",
	"GIVES CATS MANY HAPPY YEARS.",
}

func getCutsceneHeader(cutID uint8) string {
	if int(cutID) >= len(cutsceneHeaders) {
		return ""
	}
	return cutsceneHeaders[cutID]
}

func getCutsceneBoxCount(cutID uint8) uint8 {
	if cutID >= cutNpcS1Shoyu && int(cutID-cutNpcS1Shoyu) < len(npcDialogueBoxes) {
		return 1
	}
	switch cutID {
	case cutIntro:
		return uint8(len(cutIntroBoxes))
	case cutS1PreBoss:
		return uint8(len(cutS1PreBossBoxes))
	case cutS1Clear:
		return uint8(len(cutS1ClearBoxes))
	case cutS2PreBoss:
		return uint8(len(cutS2PreBossBoxes))
	case cutS2Clear:
		return uint8(len(cutS2ClearBoxes))
	case cutS3PreBoss:
		return uint8(len(cutS3PreBossBoxes))
	case cutS3Clear:
		return uint8(len(cutS3ClearBoxes))
	case cutS4Clear:
		return uint8(len(cutS4ClearBoxes))
	case cutS5PreBoss:
		return uint8(len(cutS5PreBossBoxes))
	case cutS5Phase3:
		return uint8(len(cutS5Phase3Boxes))
	case cutS5Defeat:
		return uint8(len(cutS5DefeatBoxes))
	case cutEnding:
		return uint8(len(cutEndingBoxes))
	case cutSecret100:
		return uint8(len(cutSecret100Boxes))
	default:
		return 0
	}
}

func getCutsceneBox(cutID, boxIdx uint8) cutsceneBox {
	if cutID >= cutNpcS1Shoyu && int(cutID-cutNpcS1Shoyu) < len(npcDialogueBoxes) {
		if boxIdx == 0 {
			return npcDialogueBoxes[cutID-cutNpcS1Shoyu]
		}
		return cutsceneBox{}
	}
	switch cutID {
	case cutIntro:
		if int(boxIdx) < len(cutIntroBoxes) {
			return cutIntroBoxes[boxIdx]
		}
	case cutS1PreBoss:
		if int(boxIdx) < len(cutS1PreBossBoxes) {
			return cutS1PreBossBoxes[boxIdx]
		}
	case cutS1Clear:
		if int(boxIdx) < len(cutS1ClearBoxes) {
			return cutS1ClearBoxes[boxIdx]
		}
	case cutS2PreBoss:
		if int(boxIdx) < len(cutS2PreBossBoxes) {
			return cutS2PreBossBoxes[boxIdx]
		}
	case cutS2Clear:
		if int(boxIdx) < len(cutS2ClearBoxes) {
			return cutS2ClearBoxes[boxIdx]
		}
	case cutS3PreBoss:
		if int(boxIdx) < len(cutS3PreBossBoxes) {
			return cutS3PreBossBoxes[boxIdx]
		}
	case cutS3Clear:
		if int(boxIdx) < len(cutS3ClearBoxes) {
			return cutS3ClearBoxes[boxIdx]
		}
	case cutS4Clear:
		if int(boxIdx) < len(cutS4ClearBoxes) {
			return cutS4ClearBoxes[boxIdx]
		}
	case cutS5PreBoss:
		if int(boxIdx) < len(cutS5PreBossBoxes) {
			return cutS5PreBossBoxes[boxIdx]
		}
	case cutS5Phase3:
		if int(boxIdx) < len(cutS5Phase3Boxes) {
			return cutS5Phase3Boxes[boxIdx]
		}
	case cutS5Defeat:
		if int(boxIdx) < len(cutS5DefeatBoxes) {
			return cutS5DefeatBoxes[boxIdx]
		}
	case cutEnding:
		if int(boxIdx) < len(cutEndingBoxes) {
			return cutEndingBoxes[boxIdx]
		}
	case cutSecret100:
		if int(boxIdx) < len(cutSecret100Boxes) {
			return cutSecret100Boxes[boxIdx]
		}
	}
	return cutsceneBox{}
}

func getSpeakerName(spk uint8) string {
	if int(spk) >= len(speakerNames) {
		return ""
	}
	return speakerNames[spk]
}

func getCutsceneBiome(cutID uint8) uint8 {
	if int(cutID) >= len(cutsceneBiomes) {
		return 0
	}
	return cutsceneBiomes[cutID]
}

func getCreditsLineCount() uint8 {
	return uint8(len(creditsLines))
}

func getCreditsLine(idx uint8) string {
	if int(idx) >= len(creditsLines) {
		return ""
	}
	return creditsLines[idx]
}

func getAwarenessPageLineCount(page uint8) uint8 {
	if page == 0 {
		return uint8(len(awarenessPage0Lines))
	}
	if page == 1 {
		return uint8(len(awarenessPage1Lines))
	}
	return 0
}

func getAwarenessPageLine(page, idx uint8) string {
	if page == 0 {
		if int(idx) < len(awarenessPage0Lines) {
			return awarenessPage0Lines[idx]
		}
		return ""
	}
	if page == 1 {
		if int(idx) < len(awarenessPage1Lines) {
			return awarenessPage1Lines[idx]
		}
		return ""
	}
	return ""
}
