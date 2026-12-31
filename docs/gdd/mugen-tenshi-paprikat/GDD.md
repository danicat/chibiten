# Mugen Tenshi Paprikat (無限天使パプリキャット)
## Game Design Document

> **In Loving Memory of Paprika (Age 16)**
> *Too soon, Paprika, too soon. Even when the quiet shadow comes, the love we carry outlives the night, and the living never forget.*

---

## 1. Executive Summary

*Mugen Tenshi Paprikat* is a 2D **Arcade Action Metroidvania RPG** built with **Chibiten** for the full Sega 16-bit tower of power: **Mega Drive + Mega CD + 32X** (`-target 32xcd`). It fuses the non-linear gothic exploration and RPG loot loops of *Castlevania: Symphony of the Night* with the 1990s anime swordswoman energy of *Valis* and *Magic Knight Rayearth*, the armor transformations of *Hiryu no Ken*, the grim mythic defiance of *Chakan: The Forever Man*, and the punchy arcade RPG rhythm of *Cadash*.

A 16-year-old Japanese schoolgirl named **Sophie** is pulled into a dying astral world alongside her faithful black cat familiar, **Paprika**. Armed with a magical sword and an evolving bikini armor forged from the **Soul Fragments** of a fallen god, Sophie journeys across five realms shaped by the **Four Classical Humours** and **Greek Aether** to confront **Death themselves**—and every boss standing in her path is a dark-fantasy metaphor for a real type of cancer.

### Core Specifications

| Pillar | Specification |
| :--- | :--- |
| **Provisional Title** | *Mugen Tenshi Paprikat* (無限天使パプリキャット — *Infinite Angel Paprikat*) |
| **Genre** | 2D Arcade Action Metroidvania RPG |
| **Engine & Target** | Chibiten (`-target 32xcd`: Mega Drive + Mega CD + 32X; honest Desktop/WASM parity) |
| **Visual Style** | 1990s Japanese anime OVA (crisp cel-shaded outlines, expressive eyes, painterly matte backgrounds) |
| **World Scope** | 6 interconnected levels (1 Hub World + 5 Elemental Realms), non-linear with multiple paths and 3 endings |
| **Bestiary** | 30 regular enemy types (5 per level), 6 Sub-Bosses, 6 Realm Bosses, 6 Hidden Bosses, 1 Final Boss (3 stages) |
| **NPC Roster** | 22 named NPCs (3–4 per level) for lore, subtle hints, services, and shopping |
| **Onboarding** | Classical low-hand-holding design; no tutorial level |
| **Audio** | Red Book CD-DA soundtrack composed with **Lyria 4** (90s anime BGM, citypop, J-pop) + RF5C164 PCM + 32X PWM + Z80 FM/PSG |
| **Cutscenes** | 24 FPS full-color anime Opening, Ending, and key story scenes using dual SH-2 + 32X SuperVDP streaming |
| **Vocal Themes** | Original ~1:30 Japanese vocal Opening and Ending songs |

---

## 2. Narrative, World & Themes

### 2.1 Premise

On a quiet autumn evening in Tokyo, Sophie is walking home from school with her black cat Paprika when a pale-violet eclipse swallows the neighborhood shrine. She wakes in the **Sanctuary of the Quiet Hearth**, the fractured heart of **Aion-Somatis**, a fallen god whose body once balanced the cosmos through five living principles: **Blood (Sanguine)**, **Water (Phlegm)**, **Fire (Yellow Bile)**, **Earth (Black Bile)**, and **Starlight (Aether)**.

A creeping corruption—a silent, cell-splitting blight—has thrown the five realms out of balance. From the shattered altar, a single shard of Aion-Somatis bonds to Sophie, manifesting as a crystalline sword and a radiant silver-and-crimson bikini armor. Paprika, touched by the same starlight, awakens as an astral familiar who can guide Sophie through hidden paths, sense invisible fractures in reality, and fight beside her.

To return home—and to break the pale eclipse—Sophie must reclaim the fallen god's **Soul Fragments** across the five realms and challenge **Mugen Thanatos**, the Pale Harvester waiting at the summit of the Celestial Aetherium.

### 2.2 Underlying Themes

The game embraces joyful, unapologetic 1990s anime melodrama on the surface while carrying a deeply personal emotional core underneath:

1. **Defiance in the face of mortality:** Every boss represents a form of cancer—not as a clinical lecture, but as an unjust, relentless shadow that Sophie confronts with steel, grace, and stubborn hope.
2. **Love carried past death:** Paprika is not a disposable mascot. Their quiet loyalty, shared silences at save shrines, and climactic stand in the final battle embody a bond that outlives physical loss.
3. **The living never forget:** Victory does not erase grief; it transforms grief into starlight carried forward.

### 2.3 Non-Linear Progression & Multiple Endings

Players choose their own route through the five realms. Collecting Soul Fragments evolves Sophie's armor and unlocks traversal abilities, while clever movement and secret passages allow sequence breaking.

| Ending | Unlock Condition | Outcome |
| :--- | :--- | :--- |
| **Eclipse Unbroken** *(Early / Hard Path)* | Challenge Mugen Thanatos after claiming only 3 Soul Fragments | Sophie forces the eclipse back long enough to escape, but the Astral Vessel remains fractured; bittersweet twilight epilogue. |
| **Dawn of Quiet Memory** *(Standard)* | Claim all 5 Realm Soul Fragments and defeat Mugen Thanatos | The four humours and Aether return to harmony; Sophie returns to Tokyo at sunrise, carrying Paprika's red ribbon collar. |
| **Infinite Angel — Paprika's Promise** *(True Ending)* | Claim all 5 Soul Fragments, defeat at least 4 of the 6 Hidden Bosses—including **Neuro-Astral** in Level 5 to obtain the *Starlight Bell*—then rest with Paprika at **Aion's Whisper** (Level 5 Threshold Shrine) before entering the throne room to awaken the *Paprikat* bond | Unlocks the extended 24 FPS anime Ending sequence: Sophie and Paprika's final transformation shatters the pale veil, closing on a quiet sunlit window where Paprika's warmth lingers forever. |

---

## 3. Characters: Sophie & Paprika

![Sophie and Paprika Character Concept Sheet](art/concept_sophie_paprika.png)

### 3.1 Sophie (Main Character)

- **Profile:** 16-year-old Tokyo high school student. Stubborn, warm-hearted, quick on her feet, and fiercely protective of Paprika.
- **Silhouette & Visual Readability:** Crisp dark ink outlines, flowing scarlet cape/ribbons, bright expressive anime eyes preserved at 16-bit resolution, and an iconic 90s magical bikini armor whose pauldrons, gauntlets, wings, and blade transform as she grows stronger.
- **6-Button Mega Drive Control Scheme:**

| Button | Action |
| :--- | :--- |
| **D-Pad** | Move, crouch, aim upward/diagonal slashes |
| **A** | Magical Sword Combo (3-hit ground chain, air slash, downward plunge) |
| **B** | Jump / Double-Jump / Wall-Kick (unlocked via Soul Fragments) |
| **C** | Backdash / Aerial Dash (invulnerability frames; cancelable into slash) |
| **X** | **Paprika Command** (tap for Shadow Pounce assist; hold to sniff secrets) |
| **Y** | **Soul Art** (MP-powered elemental sword wave tied to active Armor Form) |
| **Z** | **Armor Shift** (instant mid-combat cycle across unlocked Elemental Armors, *Hiryu no Ken* style) |
| **Start / Mode** | Equipment & Map Menu / Quick-Use Healing Item |

### 3.2 Sword & Bikini Armor Evolution System

Inspired by *Hiryu no Ken* and *Magic Knight Rayearth*, Sophie's sword and bikini armor physically evolve in both stats and sprite visuals as she absorbs **Soul Fragments**. Once unlocked, Sophie can **Armor Shift** (`Z`) on the fly to match enemy weaknesses or traversal puzzles.

![Sophie Armor and Sword Evolutions](art/concept_armor_evolutions.png)

| Tier / Form | Unlock Source | Visual Design | Sword & Combat Effect | Traversal Ability |
| :--- | :--- | :--- | :--- | :--- |
| **1. Initiate's Vow** | Starting Form | School skirt + silver-blue bikini breastplate, gauntlets, radiant rapier | Fast 3-hit thrust combo; balanced stats | Standard jump & backdash |
| **2. Sanguine Rose** | Sanguine Soul Fragment | Ornate crimson-and-gold winged bikini armor, flowing ruby sash, broad curved blade | Life-steal on combo finishers; *Crimson Crescent* arc wave | **Air Dash** (horizontal burst through ruby currents) |
| **3. Lacrima Pearl** | Phlegm Soul Fragment | Translucent aquamarine-and-silver scale armor, pearl tiara, mist-edged saber | Piercing frost-water thrust; slows fast projectiles | **Aqua-Glide & Water Walk** (move freely underwater) |
| **4. Choleric Aegis** | Yellow Bile Soul Fragment | Burnished brass-and-amber sun-plate armor, twin flame pauldrons, heavy blazing claymore | Guard-breaking heavy swings; *Solar Cleave* eruption | **Ignis Wall-Kick & Cracked-Wall Smash** |
| **5. Melancholic Nocturne** | Black Bile Soul Fragment | Deep indigo-and-obsidian gothic armor, silver filigree cape, crescent greatsword | High critical rate; absorbs shadow projectiles into MP | **Gravity Anchor** (walk on heavy-gravity ceilings & resist wind) |
| **6. Celestial Aether** | Aether Soul Fragment | Iridescent pearl-and-violet prism bikini armor, floating halo rings, twin energy wings | Twin-edged astral blade; *Starlight Rain* multi-hit Soul Art | **Astral Double-Jump & Prism-Rift Phase** |
| **7. Mugen Tenshi Paprikat** | Final Boss Stage 3 (full transformation when the *Paprikat* bond is awakened at Aion's Whisper; brief climax burst on Standard Path) | Luminous midnight-black, gold, and starlight angelic bikini armor with cosmic wings; Paprika fights in tandem | Combines all elemental bonuses; zero-cost *Infinite Promise* finisher | Full aerial hover during the final climax |

### 3.3 Paprika (Black Cat Familiar)

- **Profile:** A sleek, charismatic black cat with bright golden-amber eyes, a red collar with a neat red bow (which she mildly protests at home, though she looks unmistakably cute in it), and subtle starlight wisps trailing her tail.
- **Role in Gameplay:**
  - **Passive Guidance (Zero Hand-Holding):** Paprika runs ahead toward unexplored corridors, sits and paws at breakable walls, hisses softly when a Hidden Boss chamber is nearby, and curls up on velvet cushions beside Save Shrines.
  - **Active Assists (`X`):**
    1. *Shadow Pounce:* Leaps at the nearest flying or shielded enemy, breaking its guard and knocking loose bonus gold or hearts.
    2. *Secret Sniff (Hold `X`):* Emits a soft golden chime and starlight pawprints pointing toward concealed switches or illusion walls.
    3. *Starlight Ward (Auto-cooldown):* Intercepts one lethal projectile every 45 seconds with a brief astral barrier.
    4. *Soul Fetch:* Automatically collects dropped XP orbs and items that fall over spikes or pits.

---

## 4. Core Gameplay Loops, RPG & Metroidvania Systems

### 4.1 Classical Zero-Hand-Holding Onboarding

There is **no tutorial stage** and **no mandatory text popups**. The opening three screens from the Sanctuary Hearth into the Sanguine Citadel's outer bridge teach every core mechanic naturally:

1. **Screen 1 (Hearth Courtyard):** A low stone step requires a single jump (`B`); a glowing breakable brazier sits right at sword height (`A`) and bursts into an XP orb and a healing pastry.
2. **Screen 2 (Portal Arch):** Paprika trots to a cracked brick wall, taps it twice, and looks back at Sophie. Slashing it reveals a hidden charm alcove.
3. **Screen 3 (First Bridge):** A single Crimson Hemoknight telegraphs a slow lance thrust, teaching backdash (`C`) and combo timing with zero text interruption.

Optional lore and subtle hints live strictly with realm NPCs for players who choose to talk to them.

### 4.2 Non-Linear World Map & Multiple Paths

The Hub connects directly to the first three Humour Realms from the start, while cross-realm tunnels and secret elevators link adjacent realms without forcing a return to the Hub.

```mermaid
flowchart TD
    HUB["Level 0: Sanctuary of the Quiet Hearth (Hub + Shadowed Cloister)"]
    R1["Level 1: Sanguine Citadel (Blood / Air)"]
    R2["Level 2: Lacrima Abyss (Phlegm / Water)"]
    R3["Level 3: Choleric Crucible (Yellow Bile / Fire)"]
    R4["Level 4: Melancholic Catacombs (Black Bile / Earth)"]
    R5["Level 5: Celestial Aetherium (Greek Aether)"]
    FINAL["Throne of the Pale Eclipse (Mugen Thanatos)"]

    HUB <--> R1
    HUB <--> R2
    HUB <--> R3
    R1 <-->|"Aqueduct Sluice (Air Dash)"| R2
    R2 <-->|"Steam Vents (Aqua-Glide)"| R3
    R1 <-->|"Ash Lift (Wall-Kick)"| R4
    R3 <-->|"Buried Kiln Shaft (Smash)"| R4
    HUB <-->|"Sealed Crypt Gate (2 Fragments)"| R4
    HUB <-->|"Astral Spire Lift (3+ Fragments)"| R5
    R4 <-->|"Inverted Ossuary Rift (Sequence Break)"| R5
    R5 --> FINAL
```

**Multiple Paths to the Ending:**
- **Standard Route:** Hub -> Sanguine -> Phlegm -> Choler -> Melancholia -> Aether -> Final Boss.
- **Fire-First Arcade Route:** Hub -> Choler (hard early combat, high XP) -> Wall-Kick sequence-break into Melancholia -> Sanguine -> Aether.
- **Speedrun / Early Challenge Route:** Claim any 3 Soul Fragments (e.g., Sanguine + Choler + Melancholia) to unlock the Astral Spire Lift early and challenge Mugen Thanatos under-leveled.

### 4.3 RPG Progression, Loot & Saving

- **XP & Leveling (Levels 1–50):** Every slain enemy awards XP and triggers a crisp arcade damage pop-up. Leveling restores 25% HP/MP and raises five core stats: `STR` (sword damage), `VIT` (max HP & defense), `INT` (Soul Art power & MP regen), `AGI` (dash cooldown & move speed), and `LCK` (drop rate & critical chance).
- **Item Drops & Equipment:** Every regular enemy has a common drop (healing snacks, MP phials, Gold) and a rare drop (elemental rings, ribbons, Paprika collars, tempering shards). Equipment slots: **Active Armor Form** (each form pairs Sophie's evolving bikini armor with its bound magical sword), **Ribbon/Cape**, **2 Accessory Rings**, and **Paprika Charm**.
- **Save System (`sram` / `_BURAM`):** 3 checksummed save slots stored in Sega CD internal Backup RAM (`_BURAM`), recording level, XP, map discovery bitmask, defeated bosses, unlocked Soul Fragments, inventory, and active ending flags.

---

## 5. World & Level Design (6 Levels)

Each level combines a distinct classical **Humour** (or **Greek Aether**) with its own 90s-anime color palette, parallax architecture, 3–4 NPCs, 5 regular enemy types, 1 Sub-Boss, 1 Boss, and 1 Hidden Boss. **Every single boss is metaphorically inspired by a real type of cancer**, translated into gothic dark-fantasy mythology.

![Hub World, Sanguine Citadel, and Lacrima Abyss Concept Art](art/concept_realms_1_2.png)

---

### Level 0 — Hub World: *Sanctuary of the Quiet Hearth* (and *The Shadowed Cloister*)

- **Theme & Atmosphere:** Warm twilight courtyard suspended in calm clouds, lit by paper lanterns and five stained-glass portal arches. Beneath the courtyard lies the optional **Shadowed Cloister** (a secret multi-room under-crypt unlocked by breaking a hearth seal or claiming 1 Soul Fragment), giving the Hub its own full combat wing.
- **Visual Stack:** Mega Drive Plane B twilight sky with `x/palette` HBlank aurora gradient; Plane A warm stonework; 32X SuperVDP lantern glow particles and floating petals.
- **NPCs (4):**
  1. **Hana the Hearth-Keeper** *(Apothecary)* — Restores HP/MP and sells healing teas and remedies. *"Sit a moment, dear. Even angels need warm milk and a quiet fire."*
  2. **Kurogane the Relic-Smith** *(Blacksmith)* — Tempers Sophie's unlocked Armor Forms (raising both sword damage and armor defense) and refines rare enemy drops. *"Your blade remembers every shadow you cut. Bring me shards and I'll sharpen its memory."*
  3. **Old Man Galen** *(Humoral Scholar)* — Offers lore on the Four Humours, Aether, and subtle clues to Hidden Bosses. *"When blood boils or bile hardens, the body forgets its own melody."*
  4. **Mimi the Astral Peddler** *(Curiosity Shop)* — Sells Paprika charms, map compasses, and rare accessories. *"Ooh, your black cat has starlight in its whiskers! Half off on ribbon bells!"*
- **Regular Enemies (5 — Shadowed Cloister):**
  1. *Dust Mite-Wraith:* Floating lantern-moth that splits into two tiny sparks on death (12 XP; drops *Cloth Scrap* / *Linen Charm*).
  2. *Cloister Gargoyle:* Perches on arches until Sophie passes beneath, then dives diagonally (24 XP; drops *Stone Shard* / *Gargoyle Ring*).
  3. *Frayed Tapestry-Phantom:* Emerges from wall banners, whipping cursed threads (20 XP; drops *Silk Thread* / *Crimson Ribbon*).
  4. *Hearth Cinder-Imp:* Scurries along rafters tossing slow ember arcs (18 XP; drops *Warm Chestnut* / *Ember Bell*).
  5. *Shattered Cherub:* Hovering porcelain statue firing 3-way crystal needles (30 XP; drops *Angel Tear* / *Porcelain Wing*).
- **Bosses (Cancer Metaphors):**
  - **Sub-Boss — *Vespera, the Fibrous Colossus*** *(Soft-Tissue Sarcoma):* A hulking tangle of petrified sinew and courtyard vines that regenerates armor plates unless cut with fire or fast combos.
  - **Boss — *Caelus, the Ossified Warden*** *(Multiple Myeloma):* A hollowed ivory-and-gold knight guarding the Cloister vault, summoning brittle bone-pillars that shatter into marrow-lances.
  - **Hidden Boss — *Oculus-Nox, the Blind Archivist*** *(Retinoblastoma):* Concealed behind a breakable stained-glass mural; a luminous spectral eye whose blinding prism beams must be parried or backdashed.

---

### Level 1 — Sanguine Realm (Blood / Air — Warm & Moist): *Sanguine Citadel*

- **Theme & Atmosphere:** Towering baroque cathedral of ruby stained glass, elevated arterial aqueducts, sweeping iron bridges, and warm updrafts carrying crimson rose petals.
- **Traversal & Secrets:** Updraft shafts ride well with double-jump or Air Dash; sluice valves drain blood-glass cisterns to open a direct tunnel to Lacrima Abyss.
- **NPCs (4):**
  1. **Sister Carmine** *(Rose Apothecary)* — Sells vitality tonics and status cures. *"The air here beats like a fevered heart. Don't let it hurry your breath."*
  2. **Vane the Aqueduct Engineer** *(Tinkerer)* — Hints at hidden valve switches and cross-realm shortcuts. *"Three brass wheels keep the upper choir dry. Find the rusted one."*
  3. **Duchess Aurelia** *(Fallen Noble)* — Shares lore of Countess Leukaria before the blight. *"She once healed every wound in the Citadel. Now her own guards never stop multiplying."*
  4. **Pip the Bell-Tower Courier** *(Merchant)* — Sells speed boots and agile rings. *"Fast feet beat a sharp lance every time!"*
- **Regular Enemies (5):**
  1. *Crimson Hemoknight:* Gothic ruby-armored lancer with a floating blood-crystal shield; telegraphs lunges (35 XP; drops *Ruby Drop* / *Lancer Crest*).
  2. *Clot-Hound:* Agile crimson beast that leaps across aqueduct arches in pairs (28 XP; drops *Jerky* / *Fang Charm*).
  3. *Arterial Bat-Swarm:* Sweeps in sine-wave formations through stained-glass halls (22 XP; drops *Wing Dust* / *Echo Bell*).
  4. *Ruby Lancet-Mage:* Teleports between balconies casting homing ruby needles (42 XP; drops *MP Tonic* / *Mage Brooch*).
  5. *Vascular Slime:* Splits into smaller droplets when hit by non-elemental attacks (30 XP; drops *Red Gel* / *Vitality Ring*).
- **Bosses (Cancer Metaphors):**
  - **Sub-Boss — *Ferrum-Vein, the Clotted Knight*** *(Polycythemia / Myeloproliferative Disorder):* An overcharged crimson juggernaut whose heavy slams thicken the floor into slowing ruby pools.
  - **Boss — *Countess Leukaria, the Pale Tide*** *(Acute Leukemia):* A baroque crimson-and-ivory seraphic matriarch framed by thorny stained-glass halos; she floods the cathedral with relentless waves of pale, unformed wraiths until Sophie shatters her ruby core. Drops the **Sanguine Soul Fragment**.
  - **Hidden Boss — *Aneurys, the Sanguine Chimera*** *(Angiosarcoma):* A ferocious winged blood-vessel wyrm sealed atop the shattered belfry; rewards the rare *Scarlet Feather* cape.

---

### Level 2 — Phlegm Realm (Water — Cold & Moist): *Lacrima Abyss*

- **Theme & Atmosphere:** Sunken pale-alabaster Roman cisterns, glowing aquamarine waterfalls, translucent crystal arches, and serene bioluminescent mist.
- **Traversal & Secrets:** Shifting water levels alter room routes; submerged vaults reward the *Lacrima Pearl* armor with zero-drag underwater combat.
- **NPCs (3):**
  1. **Nereid Sola** *(Pearl Merchant)* — Sells water-ward charms and MP-restoring elixirs. *"Listen to the cisterns—still water hides the deepest cracks."*
  2. **Diver Toma** *(Cartographer)* — Sells partial realm maps and points toward sunken treasure. *"I saw a twin-headed shadow behind the east cascade. Too deep for me."*
  3. **The Weeping Oracle** *(Shrine Keeper)* — Offers free healing at her spring and poetic warnings about Thanatos. *"Tears are only love with nowhere left to stand."*
- **Regular Enemies (5):**
  1. *Lacrima Glass-Jelly:* Translucent pale-blue jellyfish inside a cracked alabaster lantern; pulses shockwaves (48 XP; drops *Glass Pearl* / *Lantern Ring*).
  2. *Tide-Bound Drowned:* Slow halberdier wading through waist-deep cisterns (52 XP; drops *Salted Fish* / *Anchor Charm*).
  3. *Alabaster Amphora-Mimic:* Disguised as a healing urn; springs out spitting mist orbs (55 XP; drops *Elixir* / *Mimic Tooth*).
  4. *Mist-Siren:* Hovers above waterfalls singing slow-moving sonic rings (60 XP; drops *Siren Scale* / *Aria Ribbon*).
  5. *Cistern Leech-Eel:* Bursts vertically from water surfaces to ambush careless jumps (44 XP; drops *Clear Dew* / *Tide Collar*).
- **Bosses (Cancer Metaphors):**
  - **Sub-Boss — *Bronchia, the Wheezing Automaton*** *(Mesothelioma):* A corroded, fibrous-plated diving colossus venting choking crystalline fog that shrinks safe air pockets.
  - **Boss — *Pulmonis, the Drowning Leviathan*** *(Lung / Bronchial Carcinoma):* A vast sunken sea-serpent whose calcified coral growths constrict the tidal chamber; Sophie rides rising platforms while severing its glowing air-sacs. Drops the **Phlegm Soul Fragment**.
  - **Hidden Boss — *Nephros, the Twin-Basin Hydra*** *(Renal Cell Carcinoma):* A dual-headed crystal serpent hidden behind an illusion waterfall; both heads must be felled within seconds of each other.

---

![Choleric Crucible, Melancholic Catacombs, and Celestial Aetherium Concept Art](art/concept_realms_3_4_5.png)

### Level 3 — Yellow Bile / Choler Realm (Fire — Warm & Dry): *Choleric Crucible*

- **Theme & Atmosphere:** Towering volcanic foundry of burnished brass, molten amber rivers, rotating clockwork gears, and roaring furnace spires.
- **Traversal & Secrets:** Moving gear-wheels, timed piston crushers, and cracked smelter walls hiding a direct drop shaft into the Melancholic Catacombs.
- **NPCs (4):**
  1. **Master Ignis** *(Furnace Smith)* — Imbues unlocked Armor Forms with extra elemental potency and sells attack-boosting charms. *"Anger burns fast. Discipline burns clean."*
  2. **Tessa the Gear-Tinker** *(Gadget Vendor)* — Sells throwable spark-bombs and heat wards. *"Mind the third gear! It runs backward on purpose!"*
  3. **Brother Sol** *(Kiln Keeper)* — Shares the myth of how the Crucible's amber rivers turned bitter. *"Gold was meant to warm the world, not scorch its own vessel."*
  4. **Cinder-Boy Riku** *(Collector)* — Trades rare enemy drops for unique Paprika collars. *"Your cat isn't scared of the sparks at all! So cool!"*
- **Regular Enemies (5):**
  1. *Choleric Ember-Wasp:* Clockwork brass-and-amber hornet diving with a glowing furnace stinger (70 XP; drops *Brass Gear* / *Wasp Stinger*).
  2. *Slag-Hound:* Molten-backed hound leaving brief fire trails as it charges (68 XP; drops *Spiced Jerky* / *Cinder Ring*).
  3. *Brass Piston-Knight:* Armored foundry guard wielding a telescoping hammer (82 XP; drops *Iron Ingot* / *Titan Gauntlet*).
  4. *Ochre Flame-Dancer:* Agile spirit spinning ribbons of golden fire across narrow catwalks (76 XP; drops *Sun Tea* / *Solar Ribbon*).
  5. *Kiln Salamander:* Clings to furnace ceilings, dropping amber fireballs onto the path below (74 XP; drops *Amber Scale* / *Flame Ward*).
- **Bosses (Cancer Metaphors):**
  - **Sub-Boss — *Gastron, the Acidic Cauldron*** *(Gastric Carcinoma):* A boiling brass smelter-beast whose corrosive bile waves gradually melt temporary iron walkways.
  - **Boss — *Hepatos, the Gilded Tyrant*** *(Hepatocellular / Liver Carcinoma):* A towering golden-armored clockwork emperor whose overheated, corrupted forge poisons the realm's amber rivers. Uses dual-SH2 32X SuperVDP affine-rotated gear-platforms in Phase 2 (keeping Word RAM free of Graphics ASIC contention). Drops the **Choleric Soul Fragment**.
  - **Hidden Boss — *Pancrea, the Silent Furnace*** *(Pancreatic Adenocarcinoma):* A deeply buried, mercilessly fast subterranean clockwork wyrm discovered only by smashing a hidden vent behind the main kiln; telegraphs late and hits hard, rewarding the *Amber Heart* accessory.

---

### Level 4 — Black Bile / Melancholia Realm (Earth — Cold & Dry): *Melancholic Catacombs*

- **Theme & Atmosphere:** Ancient weeping indigo-basalt ruins, petrified silver willow trees, drifting violet ash, and heavy-gravity gothic arches.
- **Traversal & Secrets:** Heavy-gravity chambers pull jumps downward until reversed by *Melancholic Nocturne* armor; crumbling tomb walls hide an inverted rift leading directly to the Celestial Aetherium.
- **NPCs (3):**
  1. **Gravedigger Moros** *(Talisman Vendor)* — Sells revival charms and curse cures. *"I dig for those who stopped fighting. You're still walking, girl."*
  2. **Lyra the Mourning Bard** *(Musician)* — Unlocks a CD-DA Sound Test jukebox in the Hub and recounts old ballads. *"A song doesn't end when the string snaps; it stays in the room."*
  3. **The Petrified Monk** *(Riddler)* — Speaks three riddles pointing to the buried root chamber of the Hidden Boss. *"Beneath the weeping stone, what grows in the dark still fears the sun."*
- **Regular Enemies (5):**
  1. *Melancholic Ash-Golem:* Hulking indigo basalt gargoyle draped in petrified roots and mourning chains (105 XP; drops *Basalt Chunk* / *Heavy Ring*).
  2. *Weeping Willow-Wisp:* Pale silver spirit drifting through petrified branches, draining MP on touch (92 XP; drops *Silver Leaf* / *Spirit Bell*).
  3. *Basalt Bone-Archer:* Fires arcing obsidian arrows from high gothic ledges (98 XP; drops *Obsidian Tip* / *Archer Bracer*).
  4. *Grave-Moth:* Giant indigo moth scattering slowing ash clouds across chasms (90 XP; drops *Ash Powder* / *Moth Cape*).
  5. *Sorrow-Shade:* Mirrors Sophie's horizontal movement before lunging with a shadow blade (112 XP; drops *Dark Tear* / *Mirror Charm*).
- **Bosses (Cancer Metaphors):**
  - **Sub-Boss — *Umbra-Dermis, the Inked Phantom*** *(Melanoma):* A swift obsidian-shadow assassin that paints expanding dark blotches across the stone floor—safe light tiles shrink until Sophie breaks its ink-lanterns.
  - **Boss — *Osteon, the Shattered Monarch*** *(Osteosarcoma):* A colossal weeping obsidian skeletal king fused with petrified branches and jagged violet bone-spires erupting from the arena floor. Drops the **Melancholic Soul Fragment**.
  - **Hidden Boss — *Colossus-Venter, the Buried Root*** *(Colorectal Carcinoma):* An ancient subterranean root-wyrm coiled through three stacked crypt chambers; players pursue it downward in a vertical chase battle.

---

### Level 5 — Aether Realm (Greek Quintessence / Celestial): *Celestial Aetherium*

- **Theme & Atmosphere:** Floating iridescent prism towers, starlight bridges suspended in a deep cosmic nebula, golden astrolabe rings, and zero-gravity crystal spires leading to the Throne of the Pale Eclipse.
- **Traversal & Secrets:** Prism portals flip vertical orientation briefly; astrolabe rings rotate via SH-2 32X SuperVDP affine transforms to align starlight bridges (reserving the Mega CD Graphics ASIC for non-combat realm-portal transitions).
- **NPCs (4):**
  1. **Astronomer Hipparchus** *(Star-Chart Vendor)* — Sells end-game accessories and reveals remaining map percentage. *"The fifth element binds the other four. Without starlight, clay is only clay."*
  2. **Seraphina the Echo** *(Fragment of Aion-Somatis)* — Explains the true nature of the Pale Eclipse and blesses Sophie's sword before the final ascent.
  3. **Lyris the Prism-Weaver** *(Master Tailor)* — Crafts ultimate ribbons and Paprika's *Starlight Crown* from boss trophies.
  4. **Aion's Whisper** *(Threshold Shrine)* — Final rest point where Paprika curls up beside Sophie before the throne doors open. If Sophie carries all 5 Soul Fragments, has defeated at least 4 Hidden Bosses, and holds the *Starlight Bell* from Neuro-Astral, resting here awakens the **Paprikat** bond for the True Ending.
- **Regular Enemies (5):**
  1. *Aether Prism-Seraph:* Floating geometric crystal angel wielding a starlight spear (145 XP; drops *Prism Shard* / *Seraph Ring*).
  2. *Astrolabe Drone:* Orbiting golden ring that fires rotating laser arcs (130 XP; drops *Gold Filament* / *Orbit Charm*).
  3. *Starlight Valkyrie:* High-speed winged lancer who clashes swords mid-air (155 XP; drops *Celestial Tonic* / *Valkyrie Plume*).
  4. *Void-Moth:* Phases in and out of visibility, dropping constellations of explosive stars (138 XP; drops *Star Dust* / *Phase Ribbon*).
  5. *Constellation Sentinel:* Tall crystalline knight projecting twin energy shields (165 XP; drops *Aether Core* / *Aegis Crest*).
- **Bosses (Cancer Metaphors):**
  - **Sub-Boss — *Thyrion, the Butterfly of Brass*** *(Thyroid Carcinoma):* A radiant twin-winged clockwork seraph that alternates between frenetic hyper-speed bursts and sluggish heavy-armor phases.
  - **Boss — *Glioma, the Crown of Static*** *(Glioblastoma):* A terrifying, luminous multi-winged neural star-angel that warps gravity and weaves psychic constellation webs across the spire. Drops the **Aether Soul Fragment**.
  - **Hidden Boss — *Neuro-Astral, the Fallen Child-Star*** *(Neuroblastoma):* A dazzling, melancholic astral chimera hidden in an inverted zero-gravity prism gallery; drops the *Starlight Bell* required (alongside 3+ other defeated Hidden Bosses and all 5 Soul Fragments) to awaken the *Paprikat* bond at Aion's Whisper.

---

## 6. Bestiary Overview & Final Boss: *Mugen Thanatos*

![Monster Bestiary Lineup](art/concept_monsters_lineup.png)

![Realm Bosses and Final Boss Mugen Thanatos](art/concept_bosses_and_death.png)

### Final Boss: *Mugen Thanatos, The Pale Harvester* (3 Evolution Stages)

- **Cancer Metaphor:** **Low-Grade Lymphoma**—the quiet, patient, slow-creeping shadow that took Paprika. Unlike loud, explosive monsters, Thanatos begins deceptively calm and serene, slowly spreading its silent nodes until it threatens to eclipse the entire sky.
- **Emotional Arc:** Sophie does not defeat Death by pretending loss does not exist; she defeats Thanatos's despair by fighting with everything she loves, with Paprika standing beside her in the final stage.

| Stage | Name | Visual & Hardware Showcase | Combat Pattern & Counterplay |
| :--- | :--- | :--- | :--- |
| **Stage 1** | **Indolent Veil** *(The Quiet Node)* | Pale-cloaked celestial reaper wearing a porcelain crescent mask; calm midnight-and-silver robe gliding over a starry floor. | Measured, graceful scythe sweeps and slow-drifting pale-violet petals. Petals deal minimal contact damage but silently stack a *Waning* debuff that caps max HP unless Sophie clears them with Soul Arts or Paprika's *Shadow Pounce*. |
| **Stage 2** | **Systemic Choir** *(The Spreading Eclipse)* | The mask cracks; the arena shatters into rotating astral shards and 256-color prism beams rendered directly by **dual SH-2s on the 32X SuperVDP** over Mega Drive VDP parallax (avoiding Mega CD Graphics ASIC Word RAM contention). | Thanatos splits into 4 orbiting pale-violet *Node Phantoms* linked by starlight threads to the central heart. Destroying nodes weakens the central barrier; ignoring them lets the choir heal and intensify. |
| **Stage 3** | **Mugen Thanatos** *(The Unforgetting Dawn)* | **32X 8-bit Packed Pixel (`320x224`, 256-color BGR555, within the 128 KB framebuffer cap) + Mega Drive VDP** dual-layer spectacle: cosmic wings of eclipsing constellations fill the background with VBlank palette cycling. Paprika leaps onto Sophie's shoulder, triggering the **Mugen Tenshi Paprikat** transformation. | High-tempo arcade climax: sweeping constellation blades, gravity shifts, and desperation eclipses. Every clash between Sophie's blade and Thanatos's scythe blooms into golden dawn light; finishing the fight triggers a playable final *Infinite Promise* slash before transitioning into the 24 FPS anime Ending. |

---

## 7. Technical Architecture (Chibiten: Mega Drive + Mega CD + 32X)

*Mugen Tenshi Paprikat* targets Chibiten's **32X CD** architecture (`-target 32xcd`, specified in `docs/spec/05-sega-cd.md` and `docs/spec/06-sega-32x.md`), coordinating all five processors in Strict Hardware Go with honest-by-default Desktop Ebitengine parity.

### 7.1 Five-Processor Workload Split

| Processor | Clock & RAM Budget | Assigned Responsibility |
| :--- | :--- | :--- |
| **Main 68000** *(Mega Drive)* | 7.67 MHz, 64 KB WRAM | Mega Drive VDP Plane A/B multi-band parallax backgrounds, Window HUD, 6-button input polling, `COMM0` frame sync, and 68K-to-SH2 DREQ FIFO asset streaming. |
| **Sub 68000** *(Mega CD)* | 12.5 MHz, 512 KB PRG-RAM | Core gameplay simulation (`segacd.SubApp`), enemy AI, RPG math/loot tables, ISO-9660 `disc.Cache`, 8-channel RF5C164 PCM SFX (`audio/pcm`), `_BURAM` saves (`sram`), and Graphics ASIC affine/Mode-7 realm-portal transitions and overworld map zooms (`asic`, run outside active dual-SH2 boss combat to avoid Word RAM contention). |
| **Master SH-2** *(32X)* | 23.01 MHz, 256 KB shared SDRAM (with Slave) + 2 KB scratchpad | Primary 32X SuperVDP renderer (`s32x.FrameSurface`): 256-color BGR555 Packed Pixel hero/boss sprites and spell VFX via **Overwrite Image** (`0x24020000` zero-cost transparency), upper-half scanline band, and 24 FPS cutscene decoder. |
| **Slave SH-2** *(32X)* | 23.01 MHz, shared SDRAM + 2 KB scratchpad | Parallel lower-half SuperVDP rasterization, particle/lighting passes, 32X Line Table raster warps, and SH-2 DMAC Channel 1 stereo **PWM audio** feeder (`audio/pwm`). |
| **Z80** *(Mega Drive)* | 3.58 MHz, 8 KB SRAM | Zero-Word-RAM `audio/z80sram` YM2612 FM + SN76489 PSG UI chimes, pause/menu stingers, and seamless bridge cues while the CD laser seeks between realms. |

### 7.2 Hybrid SuperVDP + Mega Drive VDP Layering

Using the 32X SuperVDP `PRI` and `Through` bits prevents framebuffer overdraw and keeps 60 FPS gameplay crisp:

- **Backgrounds & HUD (Mega Drive VDP):** Calm, multi-band parallax skies (`Plane B` + `x/palette` HBlank gradients), detailed 4bpp foreground terrain (`Plane A`), and razor-sharp RPG HUD (`Window` plane).
- **Hero, Bosses & Spell FX (32X SuperVDP Packed 8-bit BGR555):** Large, expressive anime sprites for Sophie, Paprika, and multi-part cancer-metaphor bosses rendered into the 128 KB 32X framebuffer using 16-bit word blits to the Overwrite Image alias—breaking the Mega Drive's 61-color and 20-sprites-per-scanline bottlenecks without losing authentic 16-bit pixel crispness.
- **Boss Spectacle:** Master and Slave SH-2 split scanline bands to render rotating clockwork gears (*Hepatos*), astrolabe rings, and shattered astral shards (*Mugen Thanatos*) directly in the 32X SuperVDP framebuffer over MD VDP parallax—avoiding Mega CD Graphics ASIC Word RAM contention during boss fights. The Graphics ASIC is reserved for dedicated realm-portal warps and overworld map zooms when SH-2 DREQ streaming is idle.

### 7.3 Breaking Traditional Cutscene Limits (24 FPS Full-Color Anime OP, ED & Story Scenes)

Traditional 1993 Mega CD FMV was trapped at 15 colors, postage-stamp resolution, and 10–15 FPS. *Mugen Tenshi Paprikat* breaks all three limits using documented 32X CD hardware capabilities:

1. **Resolution & Framing:** Authentic 1990s OVA widescreen (`256x144` or `320x160` active picture letterboxed inside `320x224`, with vertical/horizontal presentation managed zero-copy via the **32X Line Table**).
2. **Color Depth:** **Per-frame 256-color `BGR555` Packed Pixel** (`0x20004200`, dynamically quantized per frame from the 32,768-color BGR555 space and updated strictly in VBlank to avoid snow). Committing to 8-bit Packed Pixel keeps every frame well inside the 128 KB 32X framebuffer cap (`<= 51.2 KB` at `320x160`), eliminates 4bpp Mega Drive color banding, and leaves maximum bandwidth for 24 FPS cel deltas.
3. **24 FPS Streaming & Single-Laser Compliance:**
   - **Real-hardware constraint:** The Mega CD has a **single CD laser**—it cannot read ISO-9660 video sectors and play Red Book CD-DA simultaneously.
   - **Solution (Interleaved ISO Stream + 32X PWM Stereo):** The 1:30 Opening and Ending stream sequentially from ISO-9660 at 150 KB/s (`75` Mode-1 sectors/s, `~6.25 KB/frame` sustainable payload at 24 FPS). Each frame packet interleaves:
     - **~0.92 KB/frame** of 22.05 kHz stereo 4:1 IMA-ADPCM vocal audio (`22,050 * 2 * 0.5 B/s / 24 = 918.75 B/frame`, decoded in real time by Slave SH-2 into the 22.05 kHz stereo 32X PWM DMAC ring).
     - **~5.3 KB/frame** of dual-SH2-decoded RLE + 4x4 vector-quantized (VQ) anime cel-frame deltas and 512-byte BGR555 palette updates, streamed via `Sub-68K CDC DMA -> 1M/1M Word RAM -> Main-68K DREQ FIFO -> SH-2 SDRAM -> 32X Framebuffer`.
   - **Result:** Uninterrupted **24 FPS full-color anime OP and ED** with synchronized Japanese vocals on real 32X CD hardware.
   - **Story Cutscenes:** Shorter mid-game story dialogues preload character portrait cels into PRG-RAM + SDRAM, allowing **Red Book CD-DA** BGM to play uninterrupted while 32X renders full-color anime portraits with lip-sync and parallax sky motion.

---

## 8. Audio Direction, Lyria 4 Soundtrack & Vocal Themes

### 8.1 Audio Architecture

- **Red Book CD-DA (Lyria 4):** All stage, hub, and boss music is composed with **Lyria 4**, mastered to **44.1 kHz, 16-bit little-endian stereo `.wav`** for `chibiten build -cd-audio`. Musical direction blends classic 1990s anime orchestral-synth BGM (*Rayearth*, *Valis*, *Lodoss*), shimmering **citypop** chord progressions (major 7ths, funk basslines, bright electric piano, sax/synth-brass accents) in the Hub and Aether, and driving **90s J-pop** energy for action stages and vocal themes.
- **RF5C164 8-Channel PCM (`audio/pcm`):** Anime voice shouts for Sophie (*"Ikuyo, Paprika!"*, *"Mugen Slash!"*), Paprika's purrs and chirps, crisp sword clashes, and boss roars (encoded in sign-magnitude `CPCM` v1 with `0xFF` sentinel clamping).
- **32X Stereo PWM (`audio/pwm`):** Synchronized vocal audio during 24 FPS anime OP/ED streams and lush stereo ambient layers.
- **Z80 SRAM FM/PSG (`audio/z80sram`):** Menu navigation, level-up fanfares, item pickup chimes, and brief transition stingers during CD-ROM realm loads.

### 8.2 CD-DA Tracklist (Lyria 4)

| Track | Scene | Style & Tempo |
| :--- | :--- | :--- |
| **02** | Title Screen — *Starlight Promise* | 90s anime celesta, warm citypop Rhodes, soft strings (104 BPM) |
| **03** | Hub World — *Sanctuary of the Quiet Hearth* | Cozy twilight citypop ballad, fretless bass, acoustic guitar, flute (96 BPM) |
| **04** | Hub Under-Crypt — *Shadowed Cloister* | Baroque harpsichord + nocturnal synth pulse (126 BPM) |
| **05** | Level 1 — *Sanguine Citadel* | Upbeat 90s anime J-pop rock, twin synth-brass, driving slap bass (146 BPM) |
| **06** | Level 2 — *Lacrima Abyss* | Dreamy aquatic citypop, glassy DX bells, echoing saxophone (114 BPM) |
| **07** | Level 3 — *Choleric Crucible* | High-octane arcade rock, Hammond organ stabs, brass hits (156 BPM) |
| **08** | Level 4 — *Melancholic Catacombs* | Gothic neoclassical strings, weeping solo violin, deep choir (118 BPM) |
| **09** | Level 5 — *Celestial Aetherium* | Soaring 90s anime J-pop / orchestral fusion, shimmering arps (142 BPM) |
| **10** | Sub-Boss Theme — *Pulse of the Blight* | Tense syncopated FM-inspired rock + orchestral hits (162 BPM) |
| **11** | Realm Boss Theme — *Shatter the Shadow* | Heroic 90s anime battle anthem, dramatic key changes (168 BPM) |
| **12** | Hidden Boss Theme — *Silent Cell* | Urgent minor-key progressive rock with haunting piano motif (172 BPM) |
| **13** | Final Boss Stages 1–2 — *The Pale Harvester* | Grand gothic pipe organ, mournful choir, relentless timpani (150 BPM) |
| **14** | Final Boss Stage 3 — *Infinite Angel Paprikat* | Triumphant reprise of the Opening motif in full orchestral J-pop (164 BPM) |
| **15** | Game Over — *Until the Morning* | Gentle 8-second solo piano cadence (one-shot, no loop) |

### 8.3 Opening Vocal Theme (~1:30)

**Title:** *「無限の翼、黒い星」 (Mugen no Tsubasa, Kuroi Hoshi — "Infinite Wings, Black Star")*
**Style:** Energetic 1990s anime J-pop with sparkling citypop brass stabs, slap bass, bright guitar solo, and soaring female lead vocals (148 BPM, ~1:32).
**24 FPS Storyboard Highlights:** Sophie running through a twilight Tokyo street -> Paprika leaping into a violet eclipse -> magical sword & bikini armor transformation flash -> rapid action cuts across all 5 Humour Realms -> silhouette of Thanatos -> Sophie and Paprika standing side-by-side as starlight wings unfurl into the title logo.

```text
[Verse 1 — 0:00–0:24]
夕暮れの坂道　影が長く伸びて
Yūgure no sakamichi, kage ga nagaku nobite
(On the twilight hill, our shadows stretch out long)

小さな足音が　隣で笑ってる
Chiisana ashioto ga, tonari de waratteru
(Your quiet little footsteps laugh right beside me)

止まらない時計を　怖がるよりも今
Tomaranai tokei wo, kowagaru yori mo ima
(Rather than fearing the clock that never stops)

この手を伸ばそう　夜を越えるため
Kono te wo nobasō, yoru wo koeru tame
(I'll reach out this hand to cross the night)

[Pre-Chorus — 0:24–0:42]
たとえ明日が　遠く霞んでも
Tatoe ashita ga, tōku kasundemo
(Even if tomorrow fades into the mist)

君の瞳の金色が　道を照らすから
Kimi no hitomi no kin-iro ga, michi wo terasu kara
(The golden light in your eyes illuminates the road)

[Chorus — 0:42–1:14]
翔べ！無限の翼　闇を切り裂いて
Tobe! Mugen no tsubasa, yami wo kirisaite
(Fly! Infinite wings, cut straight through the dark)

涙の向こうで　まだ愛は燃えてる
Namida no mukō de, mada ai wa moeteru
(Beyond the tears, our love is still burning bright)

黒い星のように　そっと寄り添う命
Kuroi hoshi no yō ni, sotto yorisou inochi
(Like a black star quietly leaning close)

どんな運命さえ　二人なら超えられる
Donna unmei sae, futari nara koerareru
(No matter what fate waits, together we can overcome it)

[Outro — 1:14–1:32]
忘れない約束を　胸に抱きしめて
Wasurenai yakusoku wo, mune ni dakishimete
(Holding an unforgettable promise close to my heart)

さあ、夜明けの扉へ――無限天使パプリキャット！
Sā, yoake no tobira e — Mugen Tenshi Paprikat!
(Come, to the door of dawn — Infinite Angel Paprikat!)
```

### 8.4 Ending Vocal Theme (~1:30)

**Title:** *「忘れないよ、夜明けのぬくもり」 (Wasurenai yo, Yoake no Nukumori — "I Won't Forget the Warmth of Dawn")*
**Style:** Tender 1990s anime twilight ballad with warm citypop electric piano, soft brushed drums, acoustic guitar, and gentle string swell (88 BPM, ~1:34).
**24 FPS Storyboard Highlights:** Slow pan across the restored Sanctuary Hearth -> drifting starlight petals over the five peaceful realms -> Sophie waking by a sunlit Tokyo window, hand resting on Paprika's red ribbon collar -> a warm black-cat silhouette curled peacefully in the sunbeam as credits roll.

```text
[Verse 1 — 0:00–0:28]
静かな窓辺に　朝の光が満ちて
Shizuka na madobe ni, asa no hikari ga michite
(Morning light fills the quiet windowsill)

いつものクッションは　まだ少し暖かい
Itsumo no kusshon wa, mada sukoshi atatakai
(Your favorite cushion still holds a little warmth)

十六の季節を　駆け抜けた小さな背中に
Jūroku no kisetsu wo, kakenuketa chiisana senaka ni
(To the small back that ran through sixteen seasons)

「ありがとう」と囁く　風が運ぶように
"Arigatō" to sasayaku, kaze ga hakobu yō ni
(I whisper "thank you," for the morning breeze to carry)

[Pre-Chorus — 0:28–0:46]
さよならの向こうは　終わりじゃないから
Sayonara no mukō wa, owari ja nai kara
(Because beyond goodbye is not the end)

目を閉じればほら　喉を鳴らす音
Me wo tojireba hora, nodo wo narasu oto
(If I close my eyes, listen—I still hear you purring)

[Chorus — 0:46–1:18]
忘れないよ　夜明けのぬくもりを
Wasurenai yo, yoake no nukumori wo
(I won't forget the warmth of dawn)

季節が巡っても　愛は消えないまま
Kisetsu ga meguttemo, ai wa kienai mama
(Even as seasons turn, love never fades away)

星になった君が　見守るこの世界で
Hoshi ni natta kimi ga, mimamoru kono sekai de
(In this world watched over by the star you became)

私は歩いていく　笑顔を抱きしめて
Watashi wa aruite iku, egao wo dakishimete
(I will keep walking forward, holding our smiles close)

[Outro — 1:18–1:34]
また夢で会おうね　黒い小さな天使
Mata yume de aō ne, kuroi chiisana tenshi
(Let's meet again in dreams, my little black angel)

ずっと、ずっと、忘れないよ
Zutto, zutto, wasurenai yo
(Forever, and forever, I will never forget)
```

---

## 9. Studio Production Pipeline, Reference Assets & Milestones

Production follows a disciplined, reference-driven studio workflow built around Chibiten's canonical art, audio, and verification pipelines.

### 9.1 Reference-Driven Art Pipeline (`chibiten-art`)

Every visual asset moves through five gated stages before touching game code:

1. **Concept & Reference Bible:** High-resolution 90s anime Character Sheets (turnarounds, expressions, color swatches), Armor Evolution Sheets, Environment Matte Paintings, and Monster/Boss Sheets—never mixing multiple characters onto one sprite sheet.
2. **Per-Action Sprite Sheets:** Dedicated 6–8 frame high-res action sheets per character/boss form (idle, run, jump, slash combo, dash, hurt, Soul Art) on a strictly unused chroma-key background (e.g., `#FF00FF`), anchored to a fixed ground baseline.
3. **Programmatic Cutting & Quantization:** Go baker scripts perform exterior flood-fill chroma removal, 4-connected edge-sliver cleanup, **uniform cross-sheet scale locking**, and **weighted anime-eye preservation** down into 4bpp Mega Drive tiles (`RGB333`) and 8-bit 32X Packed Pixel sheets (`BGR555`).
4. **Zoomed Pixel Craft QA:** Every baker emits an `anim_qa.png` contact sheet and a `4x–6x` zoomed audit sheet to inspect eyes, outlines, scale continuity, and zero-blank solid terrain tiles.
5. **Hardware Baking:** `chibiten bake` outputs pure ROM/ISO-ready Go assets and `.PAK` archives with ZX0/UFTC compression for zero-WRAM streaming via `disc.Arena` and `disc.Cache`.

### 9.2 Audio & Cutscene Pipeline

- **Music:** Compose all 14+ BGM tracks and OP/ED vocal themes in **Lyria 4** -> master to 44.1 kHz 16-bit LE stereo `.wav` -> verify Red Book CUE layout via `chibiten build -target 32xcd`.
- **SFX & Stingers:** Author `.cmml` FM/PSG stingers (`chibiten audio check` + `audio/z80sram`), encode voice/SFX banks to `CPCM` v1 for RF5C164, and encode OP/ED vocal streams to 22.05 kHz IMA-ADPCM for 32X PWM.
- **24 FPS Cutscenes:** Storyboard -> key animation cels -> 24 FPS color master -> offline RLE/VQ + ADPCM interleaver targeting `<= 145 KB/s` sustained 1x CD-ROM throughput -> headless playback verification in PicoDrive / `ares`.

### 9.3 Production Milestones & Verification Gates

| Phase | Deliverables | Exit Gate |
| :--- | :--- | :--- |
| **M0: Pre-Production & Bible** | Final GDD, full Concept Art Bible (characters, armor evolutions, 6 environments, 30 enemies, 19 bosses), OP/ED animatics, and `chibiten.toml` multi-CPU skeleton. | All reference sheets approved; `chibiten check -target 32xcd` passes on skeleton. |
| **M1: Vertical Slice** | Playable Hub World + Level 1 (*Sanguine Citadel*) including Sophie's first 2 armor forms, Paprika assists, RPG XP/drops, 5 enemies, 1 Sub-Boss, *Countess Leukaria*, and Lyria 4 Track 03 & 05. | 60 FPS locked in `ares` and `chibiten verify` (PicoDrive) with zero VBlank DMA spills and verified audio RMS. |
| **M2: Content Alpha** | All 6 levels interconnected, all 22 NPCs, all 30 regular enemies, all 18 realm/hub bosses, 6 Armor Shifts, and `_BURAM` save/load. | Full non-linear playthrough across all 3 route archetypes verified headlessly. |
| **M3: Climax & Cutscene Beta** | 3-stage *Mugen Thanatos* final battle, *Mugen Tenshi Paprikat* transformation, 24 FPS full-color anime OP & ED with Japanese vocals, and full Lyria 4 CD-DA soundtrack. | Continuous 24 FPS OP/ED streaming verified with zero PWM FIFO underruns or laser-seek stalls. |
| **M4: Polish & Gold Master** | Balance pass (zero-hand-holding playtests), pixel-art QA sweep, all 3 endings, CD-R burn test on real Mega Drive + Mega CD + 32X hardware, and Desktop/WASM parity release. | Clean `chibiten check -profile`, `go test -race ./...`, and automated `chibiten verify` regression suite across all 6 levels. |
