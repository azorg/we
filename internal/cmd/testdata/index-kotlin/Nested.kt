package demo.complex

@Suppress("unused")
sealed class Shape

@JvmInline
data class Circle(val radius: Double) : Shape()

class Drawing {
  companion object {
    const val MAX_SHAPES = 32

    fun empty(): Drawing = Drawing()
  }

  inner class Layer(val name: String) {
    fun count(): Int = MAX_SHAPES
  }

  val label: String
    get() = "drawing"

  fun area(shape: Shape): Double = when (shape) {
    is Circle -> 3.14 * shape.radius * shape.radius
  }

  fun withRetry(attempts: Int = 3, block: () -> Unit = {}) {
    repeat(attempts) { block() }
  }
}

fun <T> List<T>.second(): T = this[1]

fun <T : Comparable<T>> Iterable<T>.maximum(): T? = this.maxOrNull()

enum class Mode(val code: Int) {
  FAST(1),
  SLOW(2);

  fun describe(): String = "mode=$code"
}

interface Factory<out T> {
  fun build(): T
}
