package driver

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func TestBuildAndRun(t *testing.T) {
	tests := []struct {
		file     string
		contains []string // expected substrings in output
		cleanup  []string // files to remove after test
	}{
		{
			file:     "hello.zn",
			contains: []string{"Hello, World!"},
		},
		{
			file:     "fibonacci.zn",
			contains: []string{"0", "1", "1", "2", "3", "5", "8", "13"},
		},
		{
			file:     "variables.zn",
			contains: []string{"Language: Zenth", "Counter: 2", "Sum 1..10: 45"},
		},
		{
			file: "objects.zn",
			contains: []string{
				"Origin:", "Corner:", "Area: 50",
				"a1: 0 2.5",
				"a2: 100 2.5",
				"a3: 1000 5",
			},
		},
		{
			file:     "match.zn",
			contains: []string{"Fizz", "Buzz", "FizzBuzz", "Wednesday", "noop_pos=3,1"},
		},
		{
			file:     "matchexpr.zn",
			contains: []string{"two", "default", "Monday", "Wednesday", "Other", "2"},
		},
		{
			file: "range.zn",
			contains: []string{
				"Range(0,5): 5",
				"0 1 2 3 4",
				"Rangei(1,5): 5",
				"1 2 3 4 5",
				"Range(0,10,2): 5",
				"0 2 4 6 8",
				"Rangei(0,10,3): 4",
				"0 3 6 9",
				"i=0 v=10",
				"i=1 v=11",
				"i=2 v=12",
				"Range(5): 5",
				"single=0,1,2,3,4",
				"contains0=true",
				"contains4=true",
				"contains5=false",
				"contains_neg=false",
				"Range(0): 0",
				"Range(-3): 0",
				"ticks=4",
			},
		},
		{
			file: "range_contains.zn",
			contains: []string{
				"true",
				"false",
				"42 in range",
				"point in bounds",
			},
		},
		{
			file: "interpolation.zn",
			contains: []string{
				"Hello World!",
				"3 + 4 = 7",
				"No interpolation here",
				"Raw {name} string",
				"Use {braces} literally",
				"Result: 30",
				"Area: 50",
				"Say: hi",
			},
		},
		{
			file:     "ifexpr.zn",
			contains: []string{"big", "not huge", "A", "42"},
		},
		{
			file:     "defaults.zn",
			contains: []string{"Hello, Alice!", "Hi, Bob!", "3", "6"},
		},
		{
			file:     "multiassign.zn",
			contains: []string{"2 1", "5"},
		},
		{
			file:     "pop.zn",
			contains: []string{"last=6", "four=4", "len=5"},
		},
		{
			file:     "addpush.zn",
			contains: []string{"after add: 4", "last=5", "after push: 5", "first=1", "second=2"},
		},
		{
			file:     "array_insert_remove.zn",
			contains: []string{"after insert: 5", "at[2]=3", "at[3]=4", "after remove: 4", "at[0]=1", "at[1]=3"},
		},
		{
			file:     "str_is_digit.zn",
			contains: []string{"5=true", "0=true", "9=true", "a=false", "[=false", ",=false", "digits=3"},
		},
		{
			file:     "grouped_expr.zn",
			contains: []string{"a=3", "b=24", "c=5"},
		},
		{
			file:     "length.zn",
			contains: []string{"len=2", "empty=0", "after=3"},
		},
		{
			file:     "in_array.zn",
			contains: []string{"found 20", "no 99", "found bob", "no dave", "found true"},
		},
		{
			file:     "exit.zn",
			contains: []string{"before exit"},
		},
		{
			file:     "loop.zn",
			contains: []string{"hello", "count=5"},
		},
		{
			file:     "file.zn",
			contains: []string{"exists=true", "name=file.zn", "ext=.zn", "read=ok", "lines=ok", "nope=false"},
		},
		{
			file: "file_sections.zn",
			contains: []string{
				"count=3",
				"first=first section line 1\nfirst section line 2",
				"second=second section line 1",
				"third=third section line 1\nthird section line 2\nthird section line 3",
			},
		},
		{
			file: "conversions.zn",
			contains: []string{
				"int_str=42",
				"int_f64=3",
				"int_true=1",
				"int_false=0",
				"f64_str=3.14",
				"f64_int=42",
				"to_int_len=3",
				"to_int_first=1",
				"to_int_last=3",
				"to_float_len=3",
				"to_float_first=1.5",
				"to_str=10,20,30",
			},
		},
		{
			file: "base_conversion.zn",
			contains: []string{
				"hex=255",
				"bin=10",
				"oct=63",
				"dec=42",
				"to_hex=ff",
				"to_bin=1010",
				"to_oct=77",
				"to_dec=42",
				"rt=deadbeef",
			},
		},
		{
			file: "numeric_funcs.zn",
			contains: []string{
				"abs_i=5",
				"abs_f=2.5",
				"min_i=3",
				"max_i=7",
				"clamp_i=10",
				"min_f=1.5",
				"max_f=2.5",
				"clamp_f=10",
				"round=4",
				"floor=3",
				"ceil=4",
				"pow=8",
				"sqrt=3",
			},
		},
		{
			file: "math_funcs.zn",
			contains: []string{
				"sin=0", "cos=1", "tan=0",
				"asin=0", "acos=0", "atan=0", "atan2=0",
				"sinh=0", "cosh=1", "tanh=0",
				"asinh=0", "acosh=0", "atanh=0",
				"log=0", "log2=3", "log10=2", "log1p=0",
				"exp=1", "exp2=8", "expm1=0",
				"cbrt=3", "trunc=3",
				"hypot=5", "mod=1", "dim=2", "copysign=-3", "remainder=1",
				"nan=true", "inf=true", "signbit=true", "pow10=1000",
				"erf=0", "erfc=1", "gamma=1", "lgamma=0",
			},
		},
		{
			file: "stats.zn",
			contains: []string{
				"total_i=40", "mean_i=5", "median_i=4.5", "stdev_i=2",
				"total_f=40", "mean_f=5", "median_f=4.5", "stdev_f=2",
				"median_even=4", "median_odd=3",
				"mean_single=42", "stdev_single=0",
			},
		},
		{
			file:     "named_args_func.zn",
			contains: []string{"1,2,3", "5,6,7"},
		},
		{
			file:     "method_defaults.zn",
			contains: []string{"Hello, world", "Hello, Alice"},
		},
		{
			file:     "split.zn",
			contains: []string{"n1=3", "this|a|dog", "n2=4", "my|dog|has|fleas"},
		},
		{
			file: "string_index.zn",
			contains: []string{
				"ch=b",
				"a0=a",
				"a2=c",
				"u0=h",
				"u1=é",
				"u2=l",
				"u4=o",
				"e0=a",
				"e1=🚀",
				"e2=日",
				"e3=本",
				"e4=z",
			},
		},
		{
			file:     "string_length.zn",
			contains: []string{"m=5", "f=5"},
		},
		{
			file:     "debug_print.zn",
			contains: []string{"This is debug code", "This is standard"},
		},
		{
			file:     "object_array.zn",
			contains: []string{"len=1", "x=1 y=2", "cleared=0"},
		},
		{
			file:     "object_print.zn",
			contains: []string{"Point(x=1, y=2, val=\"#\")", "Label<demo>"},
		},
		{
			file:     "hashmap.zn",
			contains: []string{"val=#", "len=1"},
		},
		{
			file:     "hashmap_obj_key_return.zn",
			contains: []string{"value=42"},
		},
		{
			file:     "hashmap_default.zn",
			contains: []string{"foo=3", "bar=0", "baz=42", "len=2", "x=2"},
		},
		{
			file:     "hashmap_iter.zn",
			contains: []string{"sum=6", "count=3", "nkeys=3", "vsum=6"},
		},
		{
			file:     "env.zn",
			contains: []string{"HOME=", "missing=fallback", "empty="},
		},
		{
			file:     "flag.zn",
			contains: []string{"debug=false", "times=5", "msg=Hello", "args=0"},
		},
		{
			file:     "str_contains.zn",
			contains: []string{"found world", "no xyz"},
		},
		{
			file:     "strslice.zn",
			contains: []string{"bcde", "ab", "bc", "3", "30", "3", "30", "3", "20"},
		},
		{
			file:     "string_methods.zn",
			contains: []string{"u=HELLO", "l=hello", "sw=true", "ew=true", "strip=--hi--", "stripc=--hi--", "find=2", "count=2", "repall=x-b-x", "repn=x-b-a"},
		},
		{
			file:     "tuple.zn",
			contains: []string{"a", "1", "1-x-true", "left:right", "forward:10"},
		},
		{
			file:     "named_tuple.zn",
			contains: []string{"Alice", "30", "x", "42", "Bob:95", "Carol:88"},
		},
		{
			file:     "commands_tuple.zn",
			contains: []string{"Found: 3", "forward=1"},
		},
		{
			file:     "nested_generics.zn",
			contains: []string{"2", "b", "c", "100"},
		},
		{
			file: "set.zn",
			contains: []string{
				"3",
				"found start",
				"unknown not found",
				"letters=2",
				"has a",
				"nums2=3",
				"6",
			},
		},
		{
			file: "closures.zn",
			contains: []string{
				"doubled: 2,4,6,8,10",
				"evens: 2,4",
				"chained: 30,40,50",
				"lengths: 5,3,7",
				"processed: 11,21,31",
				"typed: 3,6,9",
				"big: 20,15",
			},
		},
		{
			file: "strip_prefix.zn",
			contains: []string{
				"spec=x=5",
				"unchanged=hello",
				"trimmed=photo",
				"same=photo.png",
				"dots=.....",
				"row=ababab",
				"empty=",
			},
		},
		{
			file: "array_maxmin.zn",
			contains: []string{
				"max=9",
				"min=1",
				"single_max=42",
				"single_min=42",
				"fmax=3.14",
				"fmin=1.41",
				"neg_max=-1",
				"neg_min=-10",
			},
		},
		{
			file: "set_tuple.zn",
			contains: []string{
				"size=4",
				"after_dup=4",
				"found 6,10",
				"1,1 not found",
				"after_remove=3",
				"length=3",
				"pairs=2",
				"from_array=2",
			},
		},
		{
			file: "discard.zn",
			contains: []string{
				"count=5",
				"abc",
				"012",
			},
		},
		{
			file: "hashmap_exists.zn",
			contains: []string{
				"alice exists",
				"charlie missing",
				"charlie added",
				"has0=true",
				"has1=false",
			},
		},
		{
			file: "array_sum_sorted.zn",
			contains: []string{
				"sum=15",
				"fsum=7",
				"esum=0",
				"orig=3",
				"sorted=1,1,2,3,4,5,6,9",
				"words=apple,banana,cherry",
				"negs=-5,-1,0,3,7",
				"desc=9,6,5,4,3,2,1,1",
				"asc=1,1,2,3,4,5,6,9",
				"wdesc=cherry,banana,apple",
			},
		},
		{
			file: "reduce.zn",
			contains: []string{
				"15",
				"120",
				"5",
				"115",
				"7",
			},
		},
		{
			file: "int_base.zn",
			contains: []string{
				"10",
				"255",
				"63",
				"42",
			},
		},
		{
			file:     "assert.zn",
			contains: []string{"all assertions passed"},
		},
		{
			file:     "array_destruct.zn",
			contains: []string{"10", "20", "30", "100", "200", "1", "3", "99", "6", "4", "12"},
		},
		{
			file:     "variadic_minmax.zn",
			contains: []string{"3", "7", "2", "8", "1", "9", "0.5", "2.5"},
		},
		{
			file:     "multi_return.zn",
			contains: []string{"1 9", "3 2", "world hello"},
		},
		{
			file: "enum.zn",
			contains: []string{
				"Red",
				"Green",
				"Blue",
				"is red",
				"not blue",
				"matched green",
				"#FF0000",
				"#00FF00",
			},
		},
		{
			file: "int_limits.zn",
			contains: []string{
				"9223372036854775807",
				"-9223372036854775808",
				"9223372036854775806",
				"INT_MAX is positive",
				"INT_MIN is negative",
			},
		},
		{
			file:     "array_join.zn",
			contains: []string{"hello world", "a,b,c", "xyz", "solo", "2026-03-15"},
		},
		{
			file:     "hashmap_tuple_key.zn",
			contains: []string{"origin", "point", "true", "false", "3", "yes", "1", "2"},
		},
		{
			file:     "array_extend.zn",
			contains: []string{"6", "1 2 3 4 5 6", "2", "hello world !"},
		},
		{
			file:     "zip.zn",
			contains: []string{"Alice=95", "Bob=87", "Charlie=92", "1+10", "2+20", "1,4,7", "2,5,8", "3,6,9"},
		},
		{
			file:     "array_repeat.zn",
			contains: []string{"5", "0 0 0 0 0", "---", "1 2 1 2 1 2", "3"},
		},
		{
			file:     "modules_basic.zn",
			contains: []string{"7", "42", "20", "16"},
		},
		{
			file:     "modules_alias.zn",
			contains: []string{"300", "99"},
		},
		{
			file:     "modules_dir.zn",
			contains: []string{"15", "16", "50."},
		},
		{
			file:     "modules_qualified_type.zn",
			contains: []string{"apple: 3", "banana: 5", "2"},
		},
		{
			file: "func_type.zn",
			contains: []string{
				"apply double: 10",
				"apply closure: 15",
				"even count: 3",
				"combine add: 7",
				"var call: 14",
				"map double: 2 4 6",
				"filter even: 2 4 6",
				"reduce add: 21",
				"each: 10",
				"each: 20",
			},
		},
		{
			file: "array_get.zn",
			contains: []string{
				"get0: a", "get2: c", "get5: default", "neg: none",
				"num0: 10", "num9: -1", "chain: ''", "field3: missing",
			},
		},
		{
			file: "multiline_string.zn",
			contains: []string{
				"Hello\nWorld",
				"Welcome to Zenth!\nEnjoy coding.",
				"line one\n\nline three",
				"Usage:\n  run",
			},
		},
		{
			file: "string_pad.zn",
			contains: []string{
				"'hello     '",
				"'     hello'",
				"00042",
				"hi....",
				"toolong",
				"apples      1.50",
				"bread       2.99",
				"milk        3.25",
			},
		},
		{
			file: "enumerate.zn",
			contains: []string{
				"0: apple", "1: banana", "2: cherry",
				"idx=2 val=30", "idx=3 val=40", "idx=4 val=50",
				"0:a", "1:b", "2:c",
				"pos=2 val=25", "pos=3 val=35", "pos=4 val=45",
			},
		},
		{
			file: "tuple_destruct_for.zn",
			contains: []string{
				"Alice: 95", "Bob: 87", "Charlie: 92",
				"0=apple", "1=banana", "2=cherry",
				"x", "y", "z",
				"a 1 true", "b 2 false",
			},
		},
		{
			file:     "file_write.zn",
			contains: []string{"write=hello\n", "append=hello\nworld\n", "overwrite=replaced\n"},
			cleanup:  []string{"_write_test.txt"},
		},
		{
			file: "date.zn",
			contains: []string{
				"today:",
				"epoch: 1970-01-01",
				"jan13: 2007-01-13",
				"tomorrow: 1970-01-02",
				"next_month: 1970-02-01",
				"next_year: 1971-01-01",
				"yesterday: 1970-01-01",
				"prev_month: 1970-01-01",
				"chained: 2001-09-25",
				"formatted: 13/01/2007",
				"str:",
			},
		},
		{
			file: "ord_chr_sign_last.zn",
			contains: []string{
				"ordA=65",
				"chr65=A",
				"sign(-9)=-1",
				"sign(0)=0",
				"sign(7)=1",
				"last=30",
				"empty_last=0",
			},
		},
		{
			file: "hashmap_array_mutate.zn",
			contains: []string{
				"a=4,9,2,3,7,8",
				"tuple=x-y",
			},
		},
		{
			file: "http_url.zn",
			contains: []string{
				"encoded=hello+world+%26+zenth%3D1",
				"decoded=hello world & zenth=1",
				"base=https://api.example.com",
				"hdr=zenth",
				"after_remove=false",
			},
		},
		{
			file: "hashmap_sorted_keys.zn",
			contains: []string{
				"default=apple,banana,date,cherry",
				"asc_named=cherry,banana,date,apple",
				"desc_named=apple,banana,date,cherry",
				"asc_lower=cherry,banana,date,apple",
				"asc_pos=cherry,banana,date,apple",
				"desc_pos=apple,banana,date,cherry",
				"str_desc=k1,k3,k2",
				"str_asc=k2,k3,k1",
				"int_keys=2,5,10",
				"tuple_top=1,2",
				"tuple_low=0,0",
				"obj_top=2,3",
				"empty_len=0",
			},
		},
		{
			file: "hashmap_delete_length_empty.zn",
			contains: []string{
				"init_empty=true",
				"init_len=0",
				"filled_empty=false",
				"filled_len=3",
				"after_del_bob_exists=false",
				"after_del_bob_len=2",
				"after_del_missing_len=2",
				"drained_empty=true",
				"drained_len=0",
				"tuple_has_origin=false",
				"tuple_len=1",
				"tuple_empty=true",
				"obj_before=true",
				"obj_after=false",
				"obj_len=1",
				"obj_empty=true",
			},
		},
		{
			file: "counts.zn",
			contains: []string{
				`str_json={"a":3,"b":2,"c":1}`,
				"str_a=3",
				"str_b=2",
				"str_c=1",
				"str_len=3",
				"str_top=a,b,c",
				"empty_str=true",
				"uni_e=2",
				`mut_json={"a":1}`,
				`int_json={"1":1,"2":2,"3":3}`,
				`words_json={"apple":3,"banana":1,"cherry":1}`,
				"words_top=apple",
				"empty_arr=true",
				"tuple_12=2",
				"tuple_34=1",
				"tuple_len=2",
				"obj_12=2",
				"obj_34=1",
				"obj_len=2",
				"enum_red=2",
				"enum_blue=1",
				`set_json={"x":1,"y":1}`,
			},
		},
		{
			file: "from_ident.zn",
			contains: []string{
				"dist1=3",
				"dist2=3",
				"same=6",
				"edge=r->o",
				"span=10..25",
				"date=2026-12-02",
			},
		},
		{
			file: "json_serialize.zn",
			contains: []string{
				`compact={"name":"Stark","breed":"Husky"}`,
				"pretty={\n  \"name\": \"Stark\",\n  \"breed\": \"Husky\"\n}",
				"indent4={\n    \"name\": \"Stark\",\n    \"breed\": \"Husky\"\n}",
				"indent_only={\n   \"name\": \"Stark\",\n   \"breed\": \"Husky\"\n}",
				`pretty_false={"name":"Stark","breed":"Husky"}`,
				"dynamic={\n  \"name\": \"Stark\",\n  \"breed\": \"Husky\"\n}",
				`nested={"title":"North","dogs":[{"name":"Stark","breed":"Husky"},{"name":"Ghost","breed":"Direwolf"}]}`,
				"arr=[1,2,3]",
				"arr_pretty=[\n  1,\n  2,\n  3\n]",
				"arr_empty=[]",
				`map={"alice":10,"bob":20}`,
				"map_pretty={\n    \"alice\": 10,\n    \"bob\": 20\n}",
				`int_map={"1":"one"}`,
				"map_empty={}",
				"override=custom:42",
			},
		},
		{
			file: "json_parse.zn",
			contains: []string{
				"user=Alice:secret",
				"partial=Bob:<end>",
				"prof=Ada,36,98.5,true,admin,2,math,London,10001",
				"roundtrip=Alice:secret",
				"users=2:Alice:Bob",
				"nums=3:40",
				"scores=10:25",
				"by_id=one:two",
				"prims=42,3.5,true,hello",
				"untyped=Alice,30,true,<end>",
			},
		},
		{
			file: "str_lines_chars.zn",
			contains: []string{
				"basic_len=3",
				"basic=alpha|beta|gamma",
				"trailing_len=3",
				"trailing=one|two|three",
				"crlf_len=3",
				"crlf=x|y|z",
				"single_len=1",
				"single0=only",
				"empty_lines_len=0",
				"empty_lines_empty=true",
				"blank_len=3",
				"blank=a||b",
				"tblank_len=2",
				"tblank=a|",
				"multi=first,second,third",
				"sum=60",
				"cs_len=5",
				"cs=h-e-l-l-o",
				"uni_len=5",
				"uni1=é",
				"uni=h-é-l-l-o",
				"emoji_len=4",
				"emoji1=🚀",
				"emoji2=日",
				"emoji3=本",
				"empty_chars_len=0",
				"empty_chars_empty=true",
				"digits=123",
			},
		},
		{
			file: "is_empty.zn",
			contains: []string{
				"str_empty=true",
				"str_non_empty=false",
				"str_space=false",
				"str_stripped=true",
				"str_not_empty=true",
				"arr_empty=true",
				"arr_non_empty=false",
				"arr_lit_empty=true",
				"drained=true",
				"popped=c,b,a",
				"filtered_empty=true",
				"filtered_non_empty=false",
			},
		},
		{
			file: "any_all_find.zn",
			contains: []string{
				"arr_any_true=true",
				"arr_any_false=false",
				"arr_any_fn=true",
				"arr_all_true=true",
				"arr_all_false=false",
				"arr_all_fn=true",
				"arr_find_hit=5,true",
				"arr_find_miss=0,false",
				"arr_find_fn=6,true",
				"empty_any=false",
				"empty_all=true",
				"empty_find=0,false",
				"str_find=banana,true",
				"obj_any=true",
				"obj_all=true",
				"obj_find=Bob,true",
				"obj_find_miss=false",
				"enum_any=true",
				"enum_all=true",
				"enum_find=2:cherry,true",
				"pipe_any=true",
				"pipe_find=3,true",
				"sc_arr_any=true,2",
				"sc_arr_all=false,3",
				"range_any_true=true",
				"range_any_false=false",
				"rangei_any_true=true",
				"range_all_true=true",
				"range_all_false=false",
				"rangei_all_true=true",
				"range_find_hit=8,true",
				"range_find_miss=0,false",
				"rangei_find_end=5,true",
				"range_neg_find=4,true",
				"range_neg_all=true",
				"empty_range_any=false",
				"empty_range_all=true",
				"empty_range_find=0,false",
				"sc_range_find=3,true,3",
			},
		},
		{
			file: "inline_tests.zn",
			contains: []string{
				"double=42",
			},
		},
		{
			file: "hashmap_alias_init.zn",
			contains: []string{
				"g1: # len=1",
				"g2: @ missing=.",
				"g3: X",
				"g3 reset: true",
				"g4: A g5 missing: ?",
				"g6: Z",
				"g7: start end len=2",
				"scores: 100 95",
				"empty fn: true arg: 0",
				"boards: true true",
				"ng: N",
				"ng iter: 3,4=N",
				"other aliases: vis=1 vis2=1 sc=42 ca=5,6",
			},
		},
		{
			file: "array_rotate.zn",
			contains: []string{
				"default: b,c,a",
				"neg1: a,b,c",
				"pos2: c,a,b",
				"zero: 1,2,3,4",
				"wrap_pos: 2,3,4,1",
				"wrap_neg: 4,1,2,3",
				"empty_len: 0",
				"single: 42",
				"map: z,x,y",
			},
		},
		{
			file: "obj_value_semantics.zn",
			contains: []string{
				"track0=0,0 track1=5,7",
				"assign_copy: a=1,2 b=42,2",
				"param_copy: a=1,2",
				"eq=true neq=true diff=false",
				"nested_eq=true",
				"arr_exists_true=true",
				"arr_exists_second=true",
				"arr_exists_false=false",
				"set_len=2 set_has=true",
				"set_after_remove=1 has=false",
				"set_from_arr=2",
				"set_counts=1",
				"hm_keys=2 top=2,0",
				"temp_method=7",
				"moved_snap=6,7 mover=100,7",
				"seg_start=2,3",
				"rec_len=2 rec0=1,0 rec1=1,2",
				"map_mut=15,8",
				"print_val=Coord(x=7, y=8)",
				"tree=1,2",
			},
		},
		{
			file: "tuple_literal.zn",
			contains: []string{
				"match_delta=1,0",
				"revisited=0,0",
				"visited_len=4",
				"grid=start:goal",
				"lit_map=#:@",
				"dirs_sum=0,0",
				"if_tuple=10,20",
				"nested=1,4",
				"single=99",
				"inline_access=ok",
				"named=5,8:11,22",
				"closure=3:9",
				"grouped=20:-1",
			},
		},
		{
			file: "in_operator.zn",
			contains: []string{
				"str_in_true=true",
				"str_in_false=false",
				"str_not_in_true=true",
				"str_not_in_false=false",
				"str_neg_paren=true",
				"str_contains=true",
				"range_in_true=true",
				"range_in_false=false",
				"range_not_in=true",
				"rangei_in_true=true",
				"rangei_in_inline=true",
				"range_contains=true",
				"arr_in_true=true",
				"arr_in_false=false",
				"arr_not_in=true",
				"arr_contains=true",
				"arr_obj_in=true",
				"arr_obj_not_in=true",
				"arr_obj_contains=true",
				"arr_tuple_in=true",
				"arr_tuple_not_in=true",
				"arr_tuple_contains=true",
				"hm_str=true,true,true",
				"hm_obj_in=true",
				"hm_obj_not_in=true",
				"hm_tuple_in=true",
				"hm_tuple_not_in=true",
				"hm_tuple_contains=true",
				"set_str=true,true,true",
				"revisited=0,0",
				"set_tuple_not_in=true",
				"prec_ok=true",
				"prec_eq_ok=true",
				"var_not_ok=true",
			},
		},
		{
			file: "set_init.zn",
			contains: []string{
				"arr_tuple_init=1,true",
				"arr_tuple_after=2,true",
				"single_tuple_init=1,true",
				"single_tuple_after=2,true",
				"multi_tuple=2,true,true",
				"tuple_ctor_var=true,true",
				"prims=1,true,3,true,2,true,true",
				"objs_enums=2,true,true,2,true",
				"alias=1,true,2,true,1,true",
			},
		},
		{
			file: "int_whitespace.zn",
			contains: []string{
				"int_basic=3,42,-7,9",
				"to_int=3,-15",
				"int_base=255,10,63",
				"arr_int=1,2,-3|10,20",
				"aoc_last=3",
			},
		},
		{
			file: "set_add_bool.zn",
			contains: []string{
				"str_add=true,false,true",
				"str_len=2",
				"revisit=0,0",
				"obj_add=true,false,true,2",
				"tracker=true,false",
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.file, func(t *testing.T) {
			for _, f := range tt.cleanup {
				defer os.Remove(f)
			}
			// Find testdata relative to this test file
			input := filepath.Join("..", "..", "testdata", tt.file)
			if _, err := os.Stat(input); err != nil {
				t.Skipf("testdata not found: %s", input)
			}

			// Build to temp file
			tmpFile, err := os.CreateTemp("", "zenth-test-*")
			if err != nil {
				t.Fatal(err)
			}
			tmpFile.Close()
			defer os.Remove(tmpFile.Name())

			err = Build(Options{Input: input, Output: tmpFile.Name()})
			if err != nil {
				t.Fatalf("build failed: %v", err)
			}

			// Run the binary
			out, err := exec.Command(tmpFile.Name()).CombinedOutput()
			if err != nil {
				t.Fatalf("run failed: %v\noutput: %s", err, out)
			}

			output := string(out)
			for _, want := range tt.contains {
				if !strings.Contains(output, want) {
					t.Errorf("output missing %q\nfull output:\n%s", want, output)
				}
			}
		})
	}
}

func TestInput(t *testing.T) {
	input := filepath.Join("..", "..", "testdata", "input.zn")
	if _, err := os.Stat(input); err != nil {
		t.Skipf("testdata not found: %s", input)
	}

	tmpFile, err := os.CreateTemp("", "zenth-test-*")
	if err != nil {
		t.Fatal(err)
	}
	tmpFile.Close()
	defer os.Remove(tmpFile.Name())

	err = Build(Options{Input: input, Output: tmpFile.Name()})
	if err != nil {
		t.Fatalf("build failed: %v", err)
	}

	// When stdin is not a terminal, Input() falls back to returning the
	// initial text unmodified. So "Enter your name: " is the value.
	cmd := exec.Command(tmpFile.Name())
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("run failed: %v\noutput: %s", err, out)
	}

	output := string(out)
	if !strings.Contains(output, "Hello, Enter your name: !") {
		t.Errorf("unexpected output: %s", output)
	}
}

func TestCompileErrors(t *testing.T) {
	tests := []struct {
		file   string
		errMsg string
	}{
		{
			file:   "errors/type_mismatch.zn",
			errMsg: "type mismatch",
		},
		{
			file:   "errors/mutability.zn",
			errMsg: "cannot assign to immutable",
		},
		{
			file:   "errors/pop_too_many_args.zn",
			errMsg: "pop() takes 0 or 1 arguments",
		},
		{
			file:   "errors/arg_type_mismatch.zn",
			errMsg: "argument 1 to takes_int has type Str, expected Int",
		},
		{
			file:   "errors/undefined_identifier.zn",
			errMsg: "undefined identifier: y",
		},
		{
			file:   "errors/unknown_method.zn",
			errMsg: "type Int has no method 'foo'",
		},
		{
			file:   "errors/split_bad_arg.zn",
			errMsg: "split() separator must be Str, got Int",
		},
		{
			file:   "errors/print_bad_flag.zn",
			errMsg: "second argument to Println must be Bool, got Int",
		},
		{
			file:   "errors/print_too_many_args.zn",
			errMsg: "Println() expects 1 or 2 arguments, got 3",
		},
		{
			file:   "errors/for_range_count_type.zn",
			errMsg: "for-range count must be Int",
		},
		{
			file:   "errors/hashmap_type_arg.zn",
			errMsg: "type arguments must be type names",
		},
		{
			file:   "errors/string_length_args.zn",
			errMsg: "length() takes no arguments, got 1",
		},
		{
			file:   "errors/string_replace_bad_count.zn",
			errMsg: "replace() argument 3 must be Int",
		},
		{
			file:   "errors/numeric_min_type_mismatch.zn",
			errMsg: "Min() arguments must all be Int or all be Float",
		},
		{
			file:   "errors/env_bad_arg.zn",
			errMsg: "expected Str",
		},
		{
			file:   "errors/input_bad_arg.zn",
			errMsg: "expected Str",
		},
		{
			file:   "errors/flag_no_default.zn",
			errMsg: "Args.flag() requires a 'default' argument",
		},
		{
			file:   "errors/in_invalid_type.zn",
			errMsg: "cannot use 'in' operator on Int",
		},
		{
			file:   "errors/in_type_mismatch.zn",
			errMsg: "does not match array element type",
		},
		{
			file:   "errors/array_exists_removed.zn",
			errMsg: "has no method 'exists'",
		},
		{
			file:   "errors/set_init_empty.zn",
			errMsg: "Set() expects at least 1 argument",
		},
		{
			file:   "errors/set_init_mismatch.zn",
			errMsg: "Set() element type mismatch",
		},
		{
			file:   "errors/set_init_empty_array.zn",
			errMsg: "cannot infer element type",
		},
		{
			file:   "errors/let_array_add.zn",
			errMsg: "cannot call add() on immutable variable 'data'",
		},
		{
			file:   "errors/let_obj_field_write.zn",
			errMsg: "cannot mutate immutable variable 'c'",
		},
		{
			file:   "errors/let_obj_mutating_method.zn",
			errMsg: "cannot call move() on immutable variable 's'",
		},
		{
			file:   "errors/let_set_add.zn",
			errMsg: "cannot call add() on immutable variable 'visited'",
		},
		{
			file:   "errors/let_hashmap_write.zn",
			errMsg: "cannot mutate immutable variable 'scores'",
		},
		{
			file:   "errors/closure_filter_bool.zn",
			errMsg: "filter() closure must return Bool",
		},
		{
			file:   "errors/tuple_field_name.zn",
			errMsg: "tuple field must be numeric index",
		},
		{
			file:   "errors/tuple_type_mismatch.zn",
			errMsg: "type mismatch",
		},
		{
			file:   "errors/tuple_destructure_non_tuple.zn",
			errMsg: "tuple destructuring requires tuple value",
		},
		{
			file:   "errors/tuple_destructure_arity.zn",
			errMsg: "tuple destructuring arity mismatch",
		},
		{
			file:   "errors/named_tuple_mixed.zn",
			errMsg: "cannot mix named and positional tuple fields",
		},
		{
			file:   "errors/named_tuple_dup_field.zn",
			errMsg: "duplicate field name",
		},
		{
			file:   "errors/named_tuple_bad_field.zn",
			errMsg: "named tuple has no field",
		},
		{
			file:   "errors/named_tuple_type_mismatch.zn",
			errMsg: "type mismatch",
		},
		{
			file:   "errors/split_once_bad_arg.zn",
			errMsg: "split_once() separator must be Str",
		},
		{
			file:   "errors/to_int_bad_base.zn",
			errMsg: "to_int() base must be Int, got Str",
		},
		{
			file:   "errors/to_base_bad_arg.zn",
			errMsg: "to_base() argument must be Int, got Str",
		},
		{
			file:   "errors/hashmap_default_type.zn",
			errMsg: "hashmap default type mismatch",
		},
		{
			file:   "errors/array_max_non_numeric.zn",
			errMsg: "max() requires a numeric array",
		},
		{
			file:   "errors/repeat_bad_arg.zn",
			errMsg: "repeat() argument must be Int",
		},
		{
			file:   "errors/sum_non_numeric.zn",
			errMsg: "sum() requires a numeric array",
		},
		{
			file:   "errors/stats_non_numeric.zn",
			errMsg: "mean() requires a numeric array",
		},
		{
			file:   "errors/sorted_non_sortable.zn",
			errMsg: "sorted() requires a numeric or string array",
		},
		{
			file:   "errors/sorted_bad_arg.zn",
			errMsg: "sorted() argument must be \"asc\" or \"desc\"",
		},
		{
			file:   "errors/hashmap_sorted_keys_bad_arg.zn",
			errMsg: "sorted_keys() argument must be \"asc\" or \"desc\"",
		},
		{
			file:   "errors/hashmap_sorted_keys_non_sortable.zn",
			errMsg: "sorted_keys() requires a hashmap with numeric or string values",
		},
		{
			file:   "errors/hashmap_sorted_keys_bad_param.zn",
			errMsg: "sorted_keys() has no parameter named 'dir'",
		},
		{
			file:   "errors/hashmap_delete_bad_type.zn",
			errMsg: "delete() argument type Int does not match hashmap key type Str",
		},
		{
			file:   "errors/hashmap_delete_no_arg.zn",
			errMsg: "delete() takes exactly 1 argument, got 0",
		},
		{
			file:   "errors/hashmap_length_arg.zn",
			errMsg: "length() takes no arguments, got 1",
		},
		{
			file:   "errors/hashmap_is_empty_arg.zn",
			errMsg: "is_empty() takes no arguments, got 1",
		},
		{
			file:   "errors/str_lines_arg.zn",
			errMsg: "lines() takes no arguments, got 1",
		},
		{
			file:   "errors/str_chars_arg.zn",
			errMsg: "chars() takes no arguments, got 1",
		},
		{
			file:   "errors/str_is_empty_arg.zn",
			errMsg: "is_empty() takes no arguments, got 1",
		},
		{
			file:   "errors/array_is_empty_arg.zn",
			errMsg: "is_empty() takes no arguments, got 1",
		},
		{
			file:   "errors/range_no_args.zn",
			errMsg: "Range expects 1, 2, or 3 arguments, got 0",
		},
		{
			file:   "errors/range_bad_arg.zn",
			errMsg: "argument 1 to Range must be Int, got Str",
		},
		{
			file:   "errors/counts_str_bad_arg.zn",
			errMsg: "counts() takes no arguments, got 1",
		},
		{
			file:   "errors/counts_array_bad_arg.zn",
			errMsg: "counts() takes no arguments, got 1",
		},
		{
			file:   "errors/counts_untyped_empty.zn",
			errMsg: "counts() cannot be called on untyped empty array",
		},
		{
			file:   "errors/counts_non_comparable.zn",
			errMsg: "counts() requires an array with comparable element type",
		},
		{
			file:   "errors/http_bad_option.zn",
			errMsg: "unknown option 'invalid_opt'",
		},
		{
			file:   "errors/http_conflict_payload.zn",
			errMsg: "cannot specify both 'body' and 'json'",
		},
		{
			file:   "errors/json_bad_option.zn",
			errMsg: "json() unknown option 'foo'",
		},
		{
			file:   "errors/json_bad_pretty.zn",
			errMsg: "json() 'pretty' must be Bool",
		},
		{
			file:   "errors/json_bad_indent.zn",
			errMsg: "json() 'indent' must be Int",
		},
		{
			file:   "errors/json_positional_arg.zn",
			errMsg: "json() only accepts named arguments",
		},
		{
			file:   "errors/json_hashmap_bad_key.zn",
			errMsg: "json() requires a Hashmap with Str, Int, or Enum keys",
		},
		{
			file:   "errors/json_parse_unknown_type.zn",
			errMsg: "unknown type: NoSuchType",
		},
		{
			file:   "errors/json_parse_too_many_args.zn",
			errMsg: "json() takes 0 or 1 arguments",
		},
		{
			file:   "errors/json_parse_named_arg.zn",
			errMsg: "json() on Str does not accept named argument",
		},
		{
			file:   "errors/json_parse_bad_hashmap_key.zn",
			errMsg: "json() requires a Hashmap with Str, Int, or Enum keys",
		},
		{
			file:   "errors/multi_return_type_mismatch.zn",
			errMsg: "return type mismatch",
		},
		{
			file:   "errors/assign_int_max.zn",
			errMsg: "cannot assign to constant",
		},
		{
			file:   "errors/enum_bad_variant.zn",
			errMsg: "has no variant",
		},
		{
			file:   "errors/enum_comma_separator.zn",
			errMsg: "expected ;, got ,",
		},
		{
			file:   "errors/reduce_not_closure.zn",
			errMsg: "reduce() first argument must be a closure",
		},
		{
			file:   "errors/reduce_wrong_params.zn",
			errMsg: "reduce() closure must take exactly 2 parameters",
		},
		{
			file:   "errors/int_base_not_str.zn",
			errMsg: "Int() with base requires first argument to be Str",
		},
		{
			file:   "errors/array_destruct_non_array.zn",
			errMsg: "array destructuring requires array value",
		},
		{
			file:   "errors/array_join_non_string.zn",
			errMsg: "join() requires Array(Str)",
		},
		{
			file:   "errors/modules_no_main.zn",
			errMsg: "cannot define fn main",
		},
		{
			file:   "errors/modules_unknown_fn.zn",
			errMsg: "has no function or type 'bogus'",
		},
		{
			file:   "errors/file_write_no_arg.zn",
			errMsg: "write() takes exactly 1 argument",
		},
		{
			file:   "errors/file_write_bad_type.zn",
			errMsg: "write() argument must be Str",
		},
		{
			file:   "errors/file_append_no_arg.zn",
			errMsg: "append() takes exactly 1 argument",
		},
		{
			file:   "errors/func_type_mismatch.zn",
			errMsg: "expected Fn(...) -> Int",
		},
		{
			file:   "errors/get_bad_args.zn",
			errMsg: "get() index must be Int, got Str",
		},
		{
			file:   "errors/pad_bad_args.zn",
			errMsg: "pad_left() width must be Int, got Str",
		},
		{
			file:   "errors/date_bad_format_arg.zn",
			errMsg: "format() argument must be Str, got Int",
		},
		{
			file:   "errors/date_bad_add_arg.zn",
			errMsg: "add() value must be Int, got Str",
		},
		{
			file:   "errors/date_bad_method.zn",
			errMsg: "Date has no method 'invalid'",
		},
		{
			file:   "errors/date_today_args.zn",
			errMsg: "Date.today() takes no arguments",
		},
		{
			file:   "errors/import_missing_prefix.zn",
			errMsg: "missing './' prefix",
		},
		{
			file:   "errors/ord_bad_arg.zn",
			errMsg: "argument 1 to Ord has type Int, expected Str",
		},
		{
			file:   "errors/chr_bad_arg.zn",
			errMsg: "argument 1 to Chr has type Str, expected Int",
		},
		{
			file:   "errors/last_bad_args.zn",
			errMsg: "last() takes no arguments, got 1",
		},
		{
			file:   "errors/sign_bad_args.zn",
			errMsg: "sign() takes no arguments, got 1",
		},
		{
			file:   "errors/any_bad_return.zn",
			errMsg: "any() closure must return Bool, got Int",
		},
		{
			file:   "errors/all_bad_arg.zn",
			errMsg: "all() argument must be a closure or function",
		},
		{
			file:   "errors/range_find_bad_return.zn",
			errMsg: "find() closure must return Bool, got Int",
		},
		{
			file:   "errors/find_wrong_arity.zn",
			errMsg: "find() takes exactly 1 argument, got 0",
		},
		{
			file:   "errors/call_test_fn.zn",
			errMsg: `cannot call test function "test_something" from non-test code`,
		},
		{
			file:   "errors/assert_bad_msg.zn",
			errMsg: "Assert() message must be Str, got Int",
		},
		{
			file:   "errors/assert_eq_bad_msg.zn",
			errMsg: "AssertEq() message must be Str, got Int",
		},
		{
			file:   "errors/hashmap_empty_untyped.zn",
			errMsg: "cannot infer type for empty hashmap literal",
		},
		{
			file:   "errors/hashmap_array_empty.zn",
			errMsg: "use {} for an empty hashmap",
		},
		{
			file:   "errors/type_alias_let_mistake.zn",
			errMsg: "use 'type Grid = ...;' to define a type alias",
		},
		{
			file:   "errors/hashmap_lit_bad_val.zn",
			errMsg: "hashmap value type mismatch",
		},
		{
			file:   "errors/rotate_immutable.zn",
			errMsg: "cannot call rotate() on immutable variable 'a'",
		},
		{
			file:   "errors/rotate_bad_arg.zn",
			errMsg: "rotate() argument must be Int, got Str",
		},
		{
			file:   "errors/rotate_too_many_args.zn",
			errMsg: "rotate() takes 0 or 1 arguments, got 2",
		},
		{
			file:   "errors/obj_nil.zn",
			errMsg: "cannot use nil as Point (objects are value types and cannot be nil)",
		},
		{
			file:   "errors/obj_recursive.zn",
			errMsg: "invalid recursive obj type 'Node'",
		},
		{
			file:   "errors/obj_non_comparable_eq.zn",
			errMsg: "non-comparable fields",
		},
		{
			file:   "errors/obj_non_comparable_exists.zn",
			errMsg: "non-comparable fields",
		},
		{
			file:   "errors/tuple_empty.zn",
			errMsg: "empty tuple () is not allowed",
		},
		{
			file:   "errors/tuple_paren_mixed.zn",
			errMsg: "cannot mix named and positional tuple fields",
		},
		{
			file:   "errors/tuple_paren_single_assign.zn",
			errMsg: "expected ',' in named tuple literal",
		},
		{
			file:   "errors/set_add_wrong_return_type.zn",
			errMsg: "type mismatch",
		},
	}

	for _, tt := range tests {
		t.Run(tt.file, func(t *testing.T) {
			input := filepath.Join("..", "..", "testdata", tt.file)
			if _, err := os.Stat(input); err != nil {
				t.Skipf("testdata not found: %s", input)
			}

			err := Build(Options{Input: input, Output: "/dev/null"})
			if err == nil {
				t.Fatal("expected compile error, got none")
			}
			if !strings.Contains(err.Error(), tt.errMsg) {
				t.Errorf("expected error containing %q, got: %v", tt.errMsg, err)
			}
		})
	}
}

func TestIntTrimWhitespaceRuntimeErrors(t *testing.T) {
	cases := []struct {
		name string
		src  string
		want string
	}{
		{
			name: "whitespace only",
			src:  `fn main() { let n = Int("  \n"); Println(n); }`,
			want: `cannot convert "  \n" to int`,
		},
		{
			name: "internal whitespace",
			src:  `fn main() { let n = "1 2".to_int(); Println(n); }`,
			want: `cannot convert "1 2" to int`,
		},
		{
			name: "base whitespace only",
			src:  `fn main() { let n = Int(" \t ", 16); Println(n); }`,
			want: `cannot convert " \t " to int with base 16`,
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			dir := t.TempDir()
			srcPath := filepath.Join(dir, "main.zn")
			binPath := filepath.Join(dir, "main")
			if err := os.WriteFile(srcPath, []byte(tc.src), 0644); err != nil {
				t.Fatal(err)
			}
			if err := Build(Options{Input: srcPath, Output: binPath}); err != nil {
				t.Fatalf("build failed: %v", err)
			}
			out, err := exec.Command(binPath).CombinedOutput()
			if err == nil {
				t.Fatalf("expected runtime error, got exit 0 with output: %s", out)
			}
			if !strings.Contains(string(out), tc.want) {
				t.Errorf("expected output containing %q, got: %s", tc.want, out)
			}
		})
	}
}
