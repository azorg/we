package demo.falsepositives

// class HiddenInLineComment {
//   fun hidden(): Int = 1
// }

/*
fun hiddenInBlock(): Int = 2
class HiddenInBlock
*/

/**
 * Doc comment: class HiddenInKdoc
 * fun alsoHidden()
 */
class Real {
  val text: String = "class FakeInString { fun fake() {} }"
  val raw: String = """class FakeInRaw { fun fakeRaw() = 1 }"""
  val brace: Char = '{'
  val close: Char = '}'
  val escaped: String = "quote \" class FakeAfterEscape {"

  // fun hiddenBetween(): Int = 3
  fun visible(): String {
    /* fun hiddenNested(): Int = 4 */
    return text
  }
}

fun afterFake(): Int = 5
