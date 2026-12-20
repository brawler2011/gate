package spec

import (
	"fmt"
	"slices"
	"strings"
	"unicode"
)

type Metadata struct {
	Tags       []string `yaml:"tags,omitempty" json:"tags,omitempty"`
	Difficulty *int     `yaml:"difficulty,omitempty" json:"difficulty,omitempty"`
	Origin     *Origin  `yaml:"origin,omitempty" json:"origin,omitempty"`
}

type Origin struct {
	Name string `yaml:"name" json:"name"`
	ID   string `yaml:"id,omitempty" json:"id,omitempty"`
	URL  string `yaml:"url,omitempty" json:"url,omitempty"`
}

type Tag struct {
	ID      string   `json:"id"`
	Name    string   `json:"name"`
	Parents []string `json:"parents,omitempty"`
	Aliases []string `json:"aliases,omitempty"`
}

func tag(id, name, parents string, aliases ...string) Tag {
	return Tag{id, name, strings.Fields(parents), aliases}
}

var Tags = []Tag{
	tag("implementation", "Реализация", ""),
	tag("simulation", "Моделирование", "implementation", "симуляция"),
	tag("constructive", "Конструктивные алгоритмы", "", "constructive algorithms", "конструктив"),
	tag("ad-hoc", "Наблюдение", "", "adhoc"),
	tag("greedy", "Жадные алгоритмы", "", "жадность", "жадный алгоритм"),
	tag("brute-force", "Перебор", "", "bruteforce", "полный перебор"),
	tag("backtracking", "Поиск с возвратом", "brute-force"),
	tag("meet-in-the-middle", "Встреча посередине", "brute-force", "mitm"),
	tag("bitmask", "Битовые маски", "", "bitmasks", "маски", "маскам"),
	tag("sorting", "Сортировка", "", "sortings", "сортировки"),
	tag("binary-search", "Двоичный поиск", "", "бинпоиск", "бинарный поиск"),
	tag("binary-search-answer", "Двоичный поиск по ответу", "binary-search", "бинпоиск по ответу"),
	tag("ternary-search", "Тернарный поиск", ""),
	tag("two-pointers", "Два указателя", ""),
	tag("sliding-window", "Скользящее окно", "two-pointers"),
	tag("prefix-sums", "Префиксные суммы", "", "prefix sum"),
	tag("divide-and-conquer", "Разделяй и властвуй", ""),
	tag("dynamic-programming", "Динамическое программирование", "", "дп", "dp", "динамика"),
	tag("knapsack", "Рюкзак", "dynamic-programming", "задача о рюкзаке"),
	tag("tree-dp", "ДП по деревьям", "dynamic-programming trees", "dp on trees"),
	tag("bitmask-dp", "ДП по подмножествам", "dynamic-programming bitmask", "дп по маскам"),
	tag("digit-dp", "Цифровая динамика", "dynamic-programming"),
	tag("lis", "Наибольшая возрастающая подпоследовательность", "dynamic-programming", "нвп"),
	tag("lcs", "Наибольшая общая подпоследовательность", "dynamic-programming", "ноп"),
	tag("data-structures", "Структуры данных", ""),
	tag("stack", "Стек", "data-structures"),
	tag("queue", "Очередь", "data-structures"),
	tag("heap", "Куча", "data-structures", "priority queue"),
	tag("segment-tree", "Дерево отрезков", "data-structures trees", "segtree", "сегтри"),
	tag("lazy-propagation", "Отложенные операции", "segment-tree"),
	tag("fenwick-tree", "Дерево Фенвика", "data-structures", "fenwick", "bit"),
	tag("sparse-table", "Разреженная таблица", "data-structures"),
	tag("dsu", "Система непересекающихся множеств", "data-structures", "снм", "union find"),
	tag("treap", "Декартово дерево", "data-structures trees"),
	tag("sqrt-decomposition", "Корневая декомпозиция", "data-structures"),
	tag("graphs", "Графы", "", "graph", "граф", "графам"),
	tag("trees", "Деревья", "graphs", "tree", "деревьям"),
	tag("lca", "Наименьший общий предок", "trees"),
	tag("hld", "Тяжёлая декомпозиция", "trees", "heavy light decomposition"),
	tag("bfs", "Поиск в ширину", "graph-traversal", "обход в ширину", "breadth first search"),
	tag("graph-traversal", "Обход графа", "graphs", "dfs and similar"),
	tag("dfs", "Поиск в глубину", "graph-traversal", "обход в глубину", "depth first search"),
	tag("shortest-paths", "Кратчайшие пути", "graphs", "shortest path", "кратчайший путь"),
	tag("dijkstra", "Алгоритм Дейкстры", "shortest-paths", "дейкстра", "дейкстры"),
	tag("bellman-ford", "Алгоритм Форда — Беллмана", "shortest-paths", "форд беллман"),
	tag("floyd-warshall", "Алгоритм Флойда", "shortest-paths", "флойд"),
	tag("mst", "Минимальное остовное дерево", "graphs", "minimum spanning tree", "остов"),
	tag("kruskal", "Алгоритм Краскала", "mst", "краскал"),
	tag("prim", "Алгоритм Прима", "mst"),
	tag("flows", "Потоки", "graphs", "flow"),
	tag("max-flow", "Максимальный поток", "flows"),
	tag("min-cost-flow", "Поток минимальной стоимости", "flows"),
	tag("matching", "Паросочетание", "graphs", "matchings", "graph matchings", "паросочетания"),
	tag("bipartite", "Двудольные графы", "graphs", "двудольность"),
	tag("topological-sort", "Топологическая сортировка", "graphs", "топсорт"),
	tag("scc", "Компоненты сильной связности", "graphs"),
	tag("bridges", "Мосты", "graphs"),
	tag("euler-path", "Эйлеров путь", "graphs", "эйлеров цикл"),
	tag("strings", "Строки", "", "string", "строках"),
	tag("hashing", "Хеширование", "", "хеши", "хэши"),
	tag("trie", "Бор", "strings data-structures"),
	tag("prefix-function", "Префикс-функция", "strings", "kmp", "кмп"),
	tag("z-function", "Z-функция", "strings"),
	tag("suffix-structures", "Суффиксные структуры", "strings", "string suffix structures"),
	tag("suffix-array", "Суффиксный массив", "suffix-structures"),
	tag("expression-parsing", "Разбор выражений", "strings", "парсинг выражений"),
	tag("2-sat", "2-SAT", "graphs", "2sat"),
	tag("chinese-remainder-theorem", "Китайская теорема об остатках", "number-theory", "crt"),
	tag("scheduling", "Теория расписаний", "", "schedules", "расписания"),
	tag("aho-corasick", "Ахо-Корасик", "strings"),
	tag("math", "Математика", "", "mathematics"),
	tag("number-theory", "Теория чисел", "math"),
	tag("gcd", "Наибольший общий делитель", "number-theory", "нод", "алгоритм евклида"),
	tag("primes", "Простые числа", "number-theory"),
	tag("sieve", "Решето Эратосфена", "primes"),
	tag("modular-arithmetic", "Модульная арифметика", "number-theory"),
	tag("combinatorics", "Комбинаторика", "math"),
	tag("probability", "Теория вероятностей", "math", "вероятность", "вероятности", "probabilities"),
	tag("matrices", "Матрицы", "math"),
	tag("fft", "Быстрое преобразование Фурье", "math"),
	tag("geometry", "Геометрия", "math"),
	tag("convex-hull", "Выпуклая оболочка", "geometry"),
	tag("sweep-line", "Сканирующая прямая", "geometry"),
	tag("game-theory", "Теория игр", "", "games", "игры"),
}

func (m Metadata) Validate() error {
	if d := m.Difficulty; d != nil && !ValidDifficulty(*d) {
		return fmt.Errorf("difficulty must be 100..3500 in steps of 100")
	}
	if m.Origin != nil && strings.TrimSpace(m.Origin.Name) == "" {
		return fmt.Errorf("origin name is required")
	}
	if len(m.Tags) > len(Tags) {
		return fmt.Errorf("too many tags")
	}
	for j, id := range m.Tags {
		if slices.Contains(m.Tags[:j], id) || !slices.ContainsFunc(Tags, func(t Tag) bool { return t.ID == id }) {
			return fmt.Errorf("unknown or duplicate tag %q", id)
		}
	}
	return nil
}

func words(s string) string {
	return strings.Join(strings.FieldsFunc(strings.ToLower(s), func(r rune) bool { return !unicode.IsLetter(r) && !unicode.IsDigit(r) }), " ")
}

func ValidDifficulty(d int) bool { return d >= 100 && d <= 3500 && d%100 == 0 }

var tagNames = func() [][]string {
	names := make([][]string, len(Tags))
	for i, t := range Tags {
		for _, name := range append([]string{t.ID, t.Name}, t.Aliases...) {
			names[i] = append(names[i], " "+words(name)+" ")
		}
	}
	return names
}()

func MatchTags(query string) (ids, exact []string) {
	if query == "" {
		return nil, nil
	}
	q := " " + words(query) + " "
	for i, names := range tagNames {
		matched := false
		for _, name := range names {
			if q == name {
				exact = append(exact, Tags[i].ID)
				matched = true
				break
			}
			matched = matched || strings.Contains(q, name)
		}
		if matched {
			ids = append(ids, Tags[i].ID)
		}
	}
	return ids, exact
}

func ExternalTags(values []string) []string {
	var ids []string
	for _, v := range values {
		for _, s := range strings.Split(v, ",") {
			_, exact := MatchTags(s)
			for _, id := range exact {
				if !slices.Contains(ids, id) {
					ids = append(ids, id)
				}
			}
		}
	}
	return ids
}

// SearchTags expands only the index. The author's selection stays unchanged.
func SearchTags(ids []string) []string {
	out := append([]string{}, ids...)
	for j := 0; j < len(out); j++ {
		for _, t := range Tags {
			if t.ID == out[j] {
				for _, parent := range t.Parents {
					if !slices.Contains(out, parent) {
						out = append(out, parent)
					}
				}
			}
		}
	}
	return out
}
