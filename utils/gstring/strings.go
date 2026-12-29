package gstring

import (
	"crypto/rand"
	"errors"
	"reflect"
	"runtime"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"
)

const (
	// NonceSymbols 随机字符串可用字符集
	NonceSymbols = "0123456789abcdefghijklmnopqrstuvwxyzABCDEFGHIJKLMNOPQRSTUVWXYZ"
	// NonceLength 随机字符串的长度
	NonceLength = 32
)

// GenerateNonce 生成一个长度为 NonceLength 的随机字符串（只包含大小写字母与数字）
func GenerateNonce() (string, error) { return GenerateNonceLength(NonceLength) }

// GenerateNonceLength generates uniformly distributed alphanumeric characters.
func GenerateNonceLength(length int) (string, error) {
	if length < 0 {
		return "", errors.New("negative nonce length")
	}
	out := make([]byte, length)
	const limit = 256 - 256%len(NonceSymbols)
	for i := 0; i < length; {
		if _, err := rand.Read(out[i:]); err != nil {
			return "", err
		}
		for _, b := range out[i:] {
			if int(b) < limit {
				out[i] = NonceSymbols[int(b)%len(NonceSymbols)]
				i++
			}
		}
	}
	return string(out), nil
}

func RandomString(length int) string {
	s, _ := GenerateNonceLength(length)
	return s
}

// Join concatenates the elements of its first argument to create a single string. The separator
// string sep is placed between elements in the resulting string.
func Join(elems []string, sep string) string { return strings.Join(elems, sep) }

// NewLine new line
func NewLine() string {
	if runtime.GOOS == "windows" {
		return "\r\n"
	}
	return "\n"
}

// Sub fun
func Sub(str string, start int, length int) string {
	rs := []rune(str)
	rl := len(rs)
	end := 0

	if start < 0 {
		start = rl - 1 + start
	}
	end = start + length

	if start > end {
		start, end = end, start
	}

	if start < 0 {
		start = 0
	}
	if start > rl {
		start = rl
	}
	if end < 0 {
		end = 0
	}
	if end > rl {
		end = rl
	}
	return string(rs[start:end])
}

// ContainsString fun
func ContainsString(slice []string, item string) bool {
	set := make(map[string]struct{}, len(slice))
	for _, s := range slice {
		set[s] = struct{}{}
	}
	_, ok := set[item]
	return ok
}

// Contains fun
func Contains(target interface{}, obj interface{}) bool {
	targetValue := reflect.ValueOf(target)
	var v = reflect.TypeOf(target).Kind()
	switch v {
	case reflect.Slice, reflect.Array:
		for i := 0; i < targetValue.Len(); i++ {
			if targetValue.Index(i).Interface() == obj {
				return true
			}
		}
	case reflect.Map:
		if targetValue.MapIndex(reflect.ValueOf(obj)).IsValid() {
			return true
		}
	}
	return false
}

// PadLeft fun
func PadLeft(s string, pad string, plength int) string {
	for i := len(s); i < plength; i++ {
		s = pad + s
	}
	return s
}

// UppercaseFirst fun
func UppercaseFirst(str string) string {
	for i, v := range str {
		return string(unicode.ToUpper(v)) + str[i+1:]
	}
	return ""
}

// LowercaseFirst fun
func LowercaseFirst(str string) string {
	for i, v := range str {
		return string(unicode.ToLower(v)) + str[i+1:]
	}
	return ""
}

// Len 字符串长度，包括控制码，一个汉字长度1
func Len(str string) int {
	return utf8.RuneCountInString(str)
}

func SubString(str string, begin, length int) string {
	rs := []rune(str)
	lth := len(rs)
	if begin < 0 {
		begin = 0
	}
	if begin >= lth {
		begin = lth
	}
	end := begin + length

	if end > lth {
		end = lth
	}
	return string(rs[begin:end])
}

func StringToIntArray(arr []string) []int {
	var result = make([]int, len(arr))
	for index, val := range arr {
		result[index], _ = strconv.Atoi(val)
	}
	return result
}

func IntToStringArray(arr []int) []string {
	var result = make([]string, len(arr))
	for index, val := range arr {
		result[index] = strconv.Itoa(val)
	}
	return result
}

// RemoveRepeatSliceInt 元素去重
func RemoveRepeatSliceInt(slc []int) []int {
	if len(slc) <= 0 {
		return slc
	}
	if len(slc) < 1024 {
		// 切片长度小于1024的时候，循环来过滤
		return removeDuplicatesAndEmptyInt(slc)
	} else {
		// 大于的时候，通过map来过滤
		return removeDuplicateInt(slc)
	}
}

// 去除重复字符串和空格
func removeDuplicatesAndEmptyInt(a []int) (ret []int) {
	alen := len(a)
	for i := 0; i < alen; i++ {
		if i > 0 && a[i-1] == a[i] {
			continue
		}
		ret = append(ret, a[i])
	}
	return
}

// 通过map主键唯一的特性过滤重复元素
func removeDuplicateInt(arr []int) []int {
	resArr := make([]int, 0)
	tmpMap := make(map[int]interface{})
	for _, val := range arr {
		//判断主键为val的map是否存在
		if _, ok := tmpMap[val]; !ok {
			resArr = append(resArr, val)
			tmpMap[val] = nil
		}
	}
	return resArr
}

// RemoveRepeatSlice 元素去重
func RemoveRepeatSlice(slc []string) []string {
	if len(slc) <= 0 {
		return slc
	}
	if len(slc) < 1024 {
		// 切片长度小于1024的时候，循环来过滤
		return removeDuplicatesAndEmpty(slc)
	} else {
		// 大于的时候，通过map来过滤
		return removeDuplicate(slc)
	}
}

// 去除重复字符串和空格
func removeDuplicatesAndEmpty(a []string) (ret []string) {
	alen := len(a)
	for i := 0; i < alen; i++ {
		if (i > 0 && a[i-1] == a[i]) || len(a[i]) == 0 {
			continue
		}
		ret = append(ret, a[i])
	}
	return
}

// 通过map主键唯一的特性过滤重复元素
func removeDuplicate(arr []string) []string {
	resArr := make([]string, 0)
	tmpMap := make(map[string]interface{})
	for _, val := range arr {
		if len(val) == 0 {
			continue
		}
		//判断主键为val的map是否存在
		if _, ok := tmpMap[val]; !ok {
			resArr = append(resArr, val)
			tmpMap[val] = nil
		}
	}
	return resArr
}
