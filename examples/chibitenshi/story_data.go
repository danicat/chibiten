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
// and Mega Drive credits roll for Chibi Tenshi (GDD-01 Sections 5 & 6).
// Every displayed string is strictly <= 34 chars and uppercase ASCII 32..90.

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
var speakerNames = [7]string{
	speakerNarrator:    "",
	speakerPaprika:     "PAPRIKA",
	speakerShoyu:       "SHOYU",
	speakerSophie:      "SOPHIE",
	speakerGrumblepuff: "KING GRUMBLEPUFF",
	speakerTicktock:    "CAPTAIN TICKTOCK",
	speakerNemu:        "COUNT NEMU",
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
		line2:   "I CLAIM THESE FIVE STAR CHIMES",
		line3:   "FOR ETERNAL NO-PLAY NAPTIME!",
	},
	{
		speaker: speakerShoyu,
		line1:   "MRROW! HANG ON, SOPHIE!",
		line2:   "THE WIND IS BLOWING US TOWARD",
		line3:   "SUNLIT SKY MEADOW! HELP, PAPRIKA!",
	},
	{
		speaker: speakerPaprika,
		line1:   "NO-PLAY NAPTIME? NO WAY, HOOTY!",
		line2:   "I WILL FIND SHOYU AND SOPHIE,",
		line3:   "AND RING ALL FIVE STAR CHIMES!",
	},
}

//chibiten:rodata
var cutS1PreBossBoxes = [4]cutsceneBox{
	{
		speaker: speakerSophie,
		line1:   "MEW... PAPRIKA! YOU FOUND US!",
		line2:   "THE MEADOW STAR CHIME IS RIGHT",
		line3:   "AHEAD, BEHIND THAT BIG CLOUD!",
	},
	{
		speaker: speakerShoyu,
		line1:   "MRROW! WE WILL CHEER YOU ON FROM",
		line2:   "THE SIDELINES! LET'S SHOW THAT",
		line3:   "SOGGY BULLY WHO'S BOSS!",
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
		line2:   "TIME TO BONK SOME SUNSHINE BACK",
		line3:   "INTO THIS GRUMPY CLOUD!",
	},
}

//chibiten:rodata
var cutS1ClearBoxes = [3]cutsceneBox{
	{
		speaker: speakerPaprika,
		line1:   "WHEEE! THE MEADOW STAR CHIME IS",
		line2:   "SINGING AGAIN! THAT'S ONE DOWN,",
		line3:   "FOUR MORE TO GO!",
	},
	{
		speaker: speakerSophie,
		line1:   "MEW... HEAR THAT WARM BREEZE?",
		line2:   "THE AMBER STAR CHIME IS CALLING",
		line3:   "FROM THE HONEYCOMB WINDMILLS!",
	},
	{
		speaker: speakerShoyu,
		line1:   "MRROW! SMELLS LIKE SWEET HONEY",
		line2:   "AND STAR TREATS! RACE YOU TO",
		line3:   "THE GREAT WINDMILL BELL!",
	},
}

//chibiten:rodata
var cutS2ClearBoxes = [3]cutsceneBox{
	{
		speaker: speakerPaprika,
		line1:   "NYAA! WHAT A GOLDEN GUST!",
		line2:   "THE AMBER STAR CHIME WOKE UP",
		line3:   "EVERY WINDMILL IN THE SKY!",
	},
	{
		speaker: speakerSophie,
		line1:   "LOOK DOWN THERE! FLOATING SHIPS",
		line2:   "AND PAPER LANTERNS! THAT MUST BE",
		line3:   "LANTERN CLOUD HARBOR.",
	},
	{
		speaker: speakerShoyu,
		line1:   "HEY, MY EARS HEAR LOUD TICKING!",
		line2:   "COUNT NEMU MUST HAVE LEFT A",
		line3:   "GUARD AT THE DOCKS! STAY SHARP!",
	},
}

//chibiten:rodata
var cutS3PreBossBoxes = [4]cutsceneBox{
	{
		speaker: speakerTicktock,
		line1:   "TICK-TOCK! HALT, SKY TRESPASSERS!",
		line2:   "HARBOR CURFEW BEGAN AT EIGHT",
		line3:   "O'CLOCK! ALL CATS TO BED NOW!",
	},
	{
		speaker: speakerShoyu,
		line1:   "MRROW! SINCE WHEN DO CATS OBEY",
		line2:   "BEDTIME?! ESPECIALLY FROM A",
		line3:   "WIND-UP TEACUP OWL!",
	},
	{
		speaker: speakerTicktock,
		line1:   "INSOLENCE! MY BRASS SPRINGS ARE",
		line2:   "WOUND TO MAXIMUM! THE LANTERN",
		line3:   "STAR CHIME STAYS ON SCHEDULE!",
	},
	{
		speaker: speakerPaprika,
		line1:   "NYAA! SORRY, CAPTAIN CLOCKWORK,",
		line2:   "OUR SCHEDULE SAYS IT'S TIME TO",
		line3:   "RING THAT LANTERN STAR CHIME!",
	},
}

//chibiten:rodata
var cutS3ClearBoxes = [3]cutsceneBox{
	{
		speaker: speakerTicktock,
		line1:   "BZZT... SPRING UNWOUND...",
		line2:   "CURFEW CANCELED... HAVE A VERY",
		line3:   "PUNCTUAL EVENING, MISS ANGEL...",
	},
	{
		speaker: speakerSophie,
		line1:   "MEW... OH! THE HARBOR LANTERNS",
		line2:   "ARE GLOWING BRIGHT AGAIN! AND",
		line3:   "LOOK AT THOSE AURORA RIBBONS!",
	},
	{
		speaker: speakerPaprika,
		line1:   "THREE STAR CHIMES SAVED! ONLY",
		line2:   "TWO LEFT! NEXT STOP: CRYSTAL",
		line3:   "AURORA CAVERNS! LET'S FLY!",
	},
}

//chibiten:rodata
var cutS4ClearBoxes = [3]cutsceneBox{
	{
		speaker: speakerSophie,
		line1:   "MEW... THE CRYSTAL CHOIR GATE",
		line2:   "BUILT A BRIDGE OF STARLIGHT",
		line3:   "STRAIGHT TO THE CLOCKTOWER!",
	},
	{
		speaker: speakerShoyu,
		line1:   "MRROW! THERE'S COUNT NEMU'S",
		line2:   "STARLIT CLOCKTOWER! HE STILL",
		line3:   "HAS THE LAST CROWN STAR CHIME!",
	},
	{
		speaker: speakerPaprika,
		line1:   "FOUR CHIMES RINGING! ONE BIG",
		line2:   "OWL LEFT TO WAKE UP! HOLD ON",
		line3:   "TIGHT, SHOYU AND SOPHIE!",
	},
}

//chibiten:rodata
var cutS5PreBossBoxes = [3]cutsceneBox{
	{
		speaker: speakerNemu,
		line1:   "YAAAWN... HOOT! YOU LITTLE CATS",
		line2:   "AGAIN?! DO YOU KNOW HOW HARD IT",
		line3:   "IS TO NAP WITH CHIMES RINGING?",
	},
	{
		speaker: speakerNemu,
		line1:   "BEHOLD THE CROWN STAR CHIME!",
		line2:   "AS LORD OF NAPTIME, I SENTENCE",
		line3:   "THIS WHOLE SKY TO SILENCE! ZZZ!",
	},
	{
		speaker: speakerPaprika,
		line1:   "NYAA! NAPS ARE NICE, COUNT NEMU,",
		line2:   "BUT FRIENDS AND PLAYTIME MAKE",
		line3:   "THE SKY SHINE! GIVE IT BACK!",
	},
}

//chibiten:rodata
var cutS5Phase3Boxes = [2]cutsceneBox{
	{
		speaker: speakerNemu,
		line1:   "WHOA-HOOT! WATCH THE NIGHTCAP!",
		line2:   "MY GOLDEN POM-POM HOLDS ALL MY",
		line3:   "NAP MAGIC! FULL LULLABY POWER!",
	},
	{
		speaker: speakerShoyu,
		line1:   "MRROW! HIS GOLDEN NIGHTCAP IS",
		line2:   "SLIPPING! ONE BIG BONK, PAPRIKA!",
		line3:   "",
	},
}

//chibiten:rodata
var cutS5DefeatBoxes = [3]cutsceneBox{
	{
		speaker: speakerNemu,
		line1:   "HOOT?! MY NIGHTCAP... I'M AWAKE!",
		line2:   "OH MY FEATHERS... I WAS SO",
		line3:   "CRANKY WITHOUT MY COZY NAP!",
	},
	{
		speaker: speakerNemu,
		line1:   "PLEASE FORGIVE THIS SILLY OWL.",
		line2:   "HERE IS THE CROWN STAR CHIME.",
		line3:   "MAYBE PLAYTIME IS NOT SO BAD...",
	},
	{
		speaker: speakerPaprika,
		line1:   "NYAA! OF COURSE WE FORGIVE YOU!",
		line2:   "COME TO THE AETHER SANCTUARY!",
		line3:   "WE HAVE STAR TREATS AND SUNBEAMS!",
	},
}

//chibiten:rodata
var cutEndingBoxes = [4]cutsceneBox{
	{
		speaker: speakerNarrator,
		line1:   "ALL FIVE STAR CHIMES RING OUT",
		line2:   "ACROSS THE AETHER SANCTUARY!",
		line3:   "WARM SUNSHINE FILLS EVERY REALM.",
	},
	{
		speaker: speakerSophie,
		line1:   "MEW... THE CHIMES SOUND SWEETER",
		line2:   "THAN EVER! FOOD BOWLS AND STAR",
		line3:   "TREATS ARE READY FOR EVERYONE!",
	},
	{
		speaker: speakerNemu,
		line1:   "HOOT... THESE STAR TREATS ARE",
		line2:   "SPLENDID! PLAY FIRST, NAP AFTER",
		line3:   "IN A SUNBEAM... YAAAWN... ZZZ!",
	},
	{
		speaker: speakerPaprika,
		line1:   "WHEEE! BEST SKY PICNIC EVER!",
		line2:   "THANK YOU FOR FLYING WITH US,",
		line3:   "FRIEND! SEE YOU NEXT PLAYTIME!",
	},
}

//chibiten:rodata
var cutSecret100Boxes = [2]cutsceneBox{
	{
		speaker: speakerPaprika,
		line1:   "NYAA! YOU FOUND EVERY SINGLE",
		line2:   "STAR TREAT IN ALL FIVE REALMS!",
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
		line1:   "MRROW! TAKE THESE STARLIGHT CLAWS!",
		line2:   "PURE CAT B CLAW DEALS 2X POWER AND",
		line3:   "CRACKS ARMORED SHELLS RIGHT OPEN!",
	},
	{
		speaker: speakerSophie,
		line1:   "MEW... +2 HEARTS FOR YOU, PAPRIKA!",
		line2:   "THE MEADOW STAR CHIME ONCE KEPT",
		line3:   "THESE SKY FIELDS WARM AND SUNNY!",
	},
	{
		speaker: speakerShoyu,
		line1:   "MRROW! PAPER BALL +3 STAR TREATS!",
		line2:   "TIP: RIDE WINDMILL UPDRAFTS HIGH",
		line3:   "AND FLUTTER GLIDE ACROSS THE SKY!",
	},
	{
		speaker: speakerSophie,
		line1:   "MEW... TAKE THIS TWIN-SPIN HALO!",
		line2:   "LONGER REACH, APEX SPIN MULTI-HIT,",
		line3:   "AND IT MAGNETS STAR TREATS BACK!",
	},
	{
		speaker: speakerShoyu,
		line1:   "MRROW! LEARN MY POUNCE LUNGE!",
		line2:   "HOLD LEFT OR RIGHT + B AS PURE CAT",
		line3:   "TO DASH RIGHT THROUGH FOES FAST!",
	},
	{
		speaker: speakerSophie,
		line1:   "MEW... +2 HEARTS! STAY BRAVE!",
		line2:   "CAPTAIN TICKTOCK'S SHIELD BLOCKS:",
		line3:   "STRIKE BEHIND OR REFLECT HIS ORBS!",
	},
	{
		speaker: speakerShoyu,
		line1:   "MRROW! FRESH BALL +3 STAR TREATS!",
		line2:   "SECRET TIP: USE PURE CAT FORM IN",
		line3:   "THE LOWER CRYSTAL VAULT TUNNEL!",
	},
	{
		speaker: speakerSophie,
		line1:   "MEW... BEHOLD THE SERAPH CRESCENT!",
		line2:   "HALO THROW FIRES A PIERCING WAVE",
		line3:   "THAT SUPER-REFLECTS DREAM-ORBS!",
	},
	{
		speaker: speakerShoyu,
		line1:   "MRROW! +2 HEARTS FOR THE FINALE!",
		line2:   "COUNT NEMU IS JUST UP AHEAD!",
		line3:   "GO RING THAT CROWN STAR CHIME!",
	},
	{
		speaker: speakerSophie,
		line1:   "MEW... FULL 4 HEARTS BLESSING!",
		line2:   "WE BELIEVE IN YOU, PAPRIKA!",
		line3:   "SHINE BRIGHT IN THE FINAL BATTLE!",
	},
}

//chibiten:rodata
var creditsLines = [36]string{
	"CHIBI TENSHI",
	"THE FIVE STAR CHIMES",
	"",
	"- GAME CAST -",
	"PAPRIKA - THE CHIBI TENSHI",
	"SHOYU - AMBER-EYED PAL",
	"SOPHIE - STARRY-EYED PAL",
	"KING GRUMBLEPUFF",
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
