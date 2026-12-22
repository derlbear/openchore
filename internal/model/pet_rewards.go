package model

// starterPetRewards are added the first time pets are turned on.
var starterPetRewards = []Reward{
	{Name: "Feed my animal", Description: "A full meal for your farm animal.", Icon: "🥕", Cost: 5, PetAction: PetActionFeed},
	{Name: "Give a treat", Description: "A tasty treat: a little food and a lot of joy.", Icon: "🍎", Cost: 10, PetAction: PetActionTreat},
	{Name: "Play together", Description: "Playtime makes your animal happy.", Icon: "🎾", Cost: 5, PetAction: PetActionPlay},
	{Name: "Straw hat", Description: "A straw hat for your farm animal.", Icon: "👒", Cost: 25, PetAction: PetActionAccessory, PetItem: "straw_hat"},
	{Name: "Bandana", Description: "A bandana for your farm animal.", Icon: "🧣", Cost: 20, PetAction: PetActionAccessory, PetItem: "bandana"},
	{Name: "Flower crown", Description: "A flower crown for your farm animal.", Icon: "🌼", Cost: 30, PetAction: PetActionAccessory, PetItem: "flower_crown"},
	{Name: "Party hat", Description: "A party hat for your farm animal.", Icon: "🥳", Cost: 20, PetAction: PetActionAccessory, PetItem: "party_hat"},
	{Name: "Round glasses", Description: "Smart round glasses for your farm animal.", Icon: "👓", Cost: 20, PetAction: PetActionAccessory, PetItem: "round_glasses"},
	{Name: "Restyle coat", Description: "Give your farm animal a new coat colour.", Icon: "🎨", Cost: 30, PetAction: PetActionRestyle},
	{Name: "Design an accessory", Description: "Draw your own accessory, or use a picture, and your animal will wear it.", Icon: "🖍️", Cost: 40, PetAction: PetActionDesign},
	{Name: "Use my own picture", Description: "Make your farm animal look like a picture you drew or made.", Icon: "🖼️", Cost: 60, PetAction: PetActionPicture},
	{Name: "Treat for a friend's animal", Description: "Send a treat to an animal on a friend family's farm.", Icon: "🎁", Cost: 10, PetAction: PetActionGift},
	{Name: "Playdate", Description: "Send your animal to play on a friend family's farm for the day.", Icon: "🚜", Cost: 15, PetAction: PetActionPlaydate},
	{Name: "New animal", Description: "Trade for a different farm animal. Health, food and joy come along.", Icon: "🔁", Cost: 150, PetAction: PetActionNewAnimal},
	// One per ready-made character (model.PetCharacters). Migration 031 adds
	// the same rows to a household that turned pets on before they existed.
	{Name: "Dragon", Description: "Turn your farm animal into a friendly dragon.", Icon: "🐉", Cost: 100, PetAction: PetActionCharacter, PetItem: "dragon"},
	{Name: "Christmas gnome", Description: "Turn your farm animal into a jolly Christmas gnome.", Icon: "🎄", Cost: 100, PetAction: PetActionCharacter, PetItem: "gnome"},
	{Name: "Hippogriff", Description: "Turn your farm animal into a hippogriff: part eagle, part horse.", Icon: "🪶", Cost: 100, PetAction: PetActionCharacter, PetItem: "hippogriff"},
	{Name: "Unicorn", Description: "Turn your farm animal into a rainbow unicorn.", Icon: "🦄", Cost: 100, PetAction: PetActionCharacter, PetItem: "unicorn"},
	{Name: "Yeti", Description: "Turn your farm animal into a fluffy snow yeti.", Icon: "❄️", Cost: 100, PetAction: PetActionCharacter, PetItem: "yeti"},
	{Name: "Phoenix", Description: "Turn your farm animal into a blazing phoenix.", Icon: "🔥", Cost: 100, PetAction: PetActionCharacter, PetItem: "phoenix"},
	{Name: "Griffin", Description: "Turn your farm animal into a griffin: part eagle, part lion.", Icon: "🦁", Cost: 100, PetAction: PetActionCharacter, PetItem: "griffin"},
}

// StarterPetRewards returns the default catalog. YAML bootstraps also include wash.
func StarterPetRewards(includeWash bool) []Reward {
	rewards := append([]Reward(nil), starterPetRewards...)
	if includeWash {
		rewards = append(rewards, Reward{Name: "Wash my animal", Icon: "🫧", Cost: 5, PetAction: PetActionWash})
	}
	return rewards
}
